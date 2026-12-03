(function () {
  try {
    var pref = localStorage.getItem('kubedoctor-theme')
    var dark = pref === 'dark' || ((pref === null || pref === 'system') && matchMedia('(prefers-color-scheme: dark)').matches)
    document.documentElement.dataset.theme = dark ? 'dark' : 'light'
  } catch (e) {
    /* storage can be blocked. As such, the stylesheet falls back to the OS setting. */
  }
})()
