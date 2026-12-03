package cli

import (
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/markusewalker/kubedoctor/internal/api"
	"github.com/markusewalker/kubedoctor/internal/browser"
	"github.com/markusewalker/kubedoctor/internal/cluster"
	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/internal/reports"
	"github.com/markusewalker/kubedoctor/internal/webui"
	"github.com/spf13/cobra"
)

var (
	serveAddress   string
	serveDataDir   string
	serveNoBrowser bool
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Serve the web UI and the KubeDoctor API (read-only toward the cluster)",
	PreRunE: func(cmd *cobra.Command, args []string) error {
		_, port, err := net.SplitHostPort(serveAddress)
		if err != nil {
			return fmt.Errorf("--address: %w", err)
		}

		number, err := strconv.Atoi(port)
		if err != nil || number < 0 || number > 65535 {
			return fmt.Errorf("--address: invalid port %q", port)
		}

		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		loopback := api.IsLoopbackAddress(serveAddress)
		if !loopback {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "WARNING: listening on a non-loopback address.")
		}

		ui := webui.FS()
		if ui == nil {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "The web UI is not built into this binary. Run `npm run build` in web/ and rebuild.")
		}

		// Reports are the only thing KubeDoctor saves. Without the store the rest still works.
		store, err := openReportStore(serveDataDir)
		if err != nil {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Reports are unavailable: %v\n", err)
		} else {
			defer func() { _ = store.Close() }()
		}

		options := api.Options{
			ClientFor: func(contextName string) (*cluster.Client, error) {
				if contextName == "" {
					contextName = kubeContext
				}

				return cluster.NewClient(kubeconfig, contextName)
			},
			Contexts: func() (models.ContextList, error) {
				list, err := cluster.ListContexts(kubeconfig)

				return list.WithDefault(kubeContext), err
			},
			Logger:       log.New(cmd.ErrOrStderr(), "", log.LstdFlags),
			LoopbackOnly: loopback,
			UI:           ui,
		}

		// Assign only when open: a nil *SQLiteStore inside the interface would not be nil.
		if store != nil {
			options.Reports = store
		}

		handler := api.NewHandler(options)

		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		var opts []api.ServeOption

		// If the web UI is available, the user has not disabled the browser and the environment suggests
		// opening a browser, then set up the on-listening hook to open the browser.
		if ui != nil && !serveNoBrowser && browser.ShouldOpen(os.Getenv) {
			opts = append(opts, api.WithOnListening(func(addr net.Addr) {
				url, err := browser.URLFor(addr)
				if err == nil {
					err = browser.Open(url)
					if err != nil {
						_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Failed to open browser: %v\n", err)
					}
				}

				if err != nil {
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Could not open a browser: %v\n", err)
				}
			}))
		}

		return api.Serve(ctx, serveAddress, handler, cmd.ErrOrStderr(), opts...)
	},
}

// openReportStore opens the report database in dir, or in KubeDoctor's folder under the
// user's config directory when dir is empty.
func openReportStore(dir string) (*reports.SQLiteStore, error) {
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, fmt.Errorf("find a data directory (use --data-dir): %w", err)
		}

		dir = filepath.Join(base, "kubedoctor")
	}

	return reports.Open(filepath.Join(dir, "reports.db"))
}

func init() {
	serveCmd.Flags().StringVar(&serveDataDir, "data-dir", "", "Directory for saved reports (default: kubedoctor under the user config directory)")
	serveCmd.Flags().StringVar(&serveAddress, "address", "127.0.0.1:8080", "Address to listen on (host:port)")
	serveCmd.Flags().BoolVar(&serveNoBrowser, "no-browser", false, "Do not open the web UI in a browser")
}
