import { spawn } from 'node:child_process'
import { existsSync, mkdirSync, mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

import gifenc from 'gifenc'
import pngjs from 'pngjs'
import puppeteer from 'puppeteer-core'

import { startCluster } from './cluster.mjs'

const { GIFEncoder, applyPalette, quantize } = gifenc
const { PNG } = pngjs

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..')
const demo = path.join(root, 'docs/demo')
const binary = path.join(root, 'bin/kubedoctor')
const CLUSTER_PORT = 18900
const SERVER_PORT = 18901
const base = `http://127.0.0.1:${SERVER_PORT}`

const chromeCandidates = [
  process.env.CHROME_PATH,
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  '/usr/bin/google-chrome',
  '/usr/bin/google-chrome-stable',
  '/usr/bin/chromium',
  '/usr/bin/chromium-browser',
].filter(Boolean)

const chrome = chromeCandidates.find((candidate) => existsSync(candidate))
if (!chrome) throw new Error('Chrome was not found. Set CHROME_PATH to its executable.')
if (!existsSync(binary)) throw new Error('bin/kubedoctor was not found. Build the web UI and then the binary first.')

mkdirSync(demo, { recursive: true })

const work = mkdtempSync(path.join(tmpdir(), 'kubedoctor-demo-'))
const kubeconfig = path.join(work, 'demo.yaml')
writeFileSync(
  kubeconfig,
  `apiVersion: v1
kind: Config
clusters: [{name: demo, cluster: {server: "http://127.0.0.1:${CLUSTER_PORT}"}}]
users: [{name: demo, user: {}}]
contexts: [{name: demo, context: {cluster: demo, user: demo}}]
current-context: demo
`,
)

const cluster = await startCluster(CLUSTER_PORT)
const browser = await puppeteer.launch({ executablePath: chrome, headless: true })
const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

// withServer is a function that starts a fresh KubeDoctor server with its own empty report store and 
// runs the provided callback against it.
async function withServer(name, run) {
  const dataDir = mkdtempSync(path.join(work, `${name}-`))
  const child = spawn(binary, ['serve', '--kubeconfig', kubeconfig, '--address', `127.0.0.1:${SERVER_PORT}`, '--no-browser', '--data-dir', dataDir], { stdio: 'ignore' })

  try {
    for (let attempt = 0; ; attempt++) {
      try {
        if ((await fetch(`${base}/healthz`)).ok) break
      } catch {
        if (attempt > 50) throw new Error('kubedoctor serve did not start')
      }
      await wait(100)
    }

    await run()
  } finally {
    child.kill()
    await wait(300)
  }
}

async function newPage(width, height, theme) {
  const page = await browser.newPage()
  await page.setViewport({ width, height, deviceScaleFactor: 1 })
  await page.evaluateOnNewDocument((value) => localStorage.setItem('kubedoctor-theme', value), theme)

  return page
}

const waitText = (page, text) => page.waitForFunction((value) => document.body.innerText.includes(value), { timeout: 20000 }, text)

async function press(page, label) {
  await page.evaluate((value) => {
    Array.from(document.querySelectorAll('button, a')).find((element) => element.textContent.trim() === value)?.click()
  }, label)
}

async function open(page, route, text) {
  await page.goto(base + route, { waitUntil: 'networkidle0' })
  await waitText(page, text)
  await wait(500)
}

async function saveReport(page, title) {
  await press(page, 'Save report')
  await page.waitForSelector('form[aria-label="Save report"] input')
  await page.type('form[aria-label="Save report"] input', title)
}

/** selectNode is a function that clicks a pod in the topology graph and waits for its details to appear. */
async function selectNode(page, name) {
  await page.evaluate((value) => {
    Array.from(document.querySelectorAll('.react-flow__node'))
      .find((node) => node.textContent.includes(value))
      ?.click()
  }, name)
  await waitText(page, `Pod ${name}`)

  await page.evaluate(() => window.scrollTo(0, 380))
  await wait(500)
}

async function record() {
  cluster.reset()

  const encoder = GIFEncoder()
  const page = await newPage(1100, 900, 'dark')
  let count = 0
  const frame = async (delay) => {
    const png = Buffer.from(await page.screenshot({ type: 'png' }))

    if (process.env.DEMO_FRAMES) {
      mkdirSync(process.env.DEMO_FRAMES, { recursive: true })
      writeFileSync(path.join(process.env.DEMO_FRAMES, `frame-${String(++count).padStart(2, '0')}.png`), png)
    }

    const { data, width, height } = PNG.sync.read(png)
    const palette = quantize(data, 256)
    encoder.writeFrame(applyPalette(data, palette), width, height, { palette, delay })
  }

  const openTopology = async () => {
    await open(page, '/topology?view=all', 'Show')
    await page.waitForSelector('.react-flow__node')
    await wait(800)
  }

  await withServer('gif', async () => {
    await open(page, '/', 'Overall status')
    await frame(2500)

    await open(page, '/findings', 'What is wrong')
    await frame(3000)

    await openTopology()
    await frame(2500)
    await selectNode(page, 'api-5c8d7-x2k9q')
    await frame(3000)
    await selectNode(page, 'payments-6b4f9-m7t2p')
    await frame(3000)

    await open(page, '/findings', 'What is wrong')
    await saveReport(page, 'Before the fix')
    await frame(1500)
    await press(page, 'Save')
    await waitText(page, 'Saved “Before the fix”')
    await frame(1200)

    cluster.fix()
    await openTopology()
    await frame(2500)

    await open(page, '/', 'Overall status')
    await frame(2000)

    await open(page, '/findings', 'No issues found')
    await saveReport(page, 'After the fix')
    await press(page, 'Save')
    await waitText(page, 'Saved “After the fix”')

    await open(page, '/reports', 'Before the fix')
    await frame(2000)

    for (const box of await page.$$('input[type=checkbox]')) {
      await box.click()
      await wait(150)
    }
    await frame(1500)

    await press(page, 'Compare selected (2/2)')
    await waitText(page, 'Comparing reports')
    await wait(500)
    await frame(4000)

    await open(page, '/clusters', 'Check all')
    await press(page, 'Check all')
    await page.waitForNetworkIdle({ idleTime: 600 })
    await frame(3000)
  })

  encoder.finish()
  writeFileSync(path.join(demo, 'demo.gif'), encoder.bytes())
  await page.close()
}

try {
  await record()
  console.log(`Wrote ${path.relative(root, path.join(demo, 'demo.gif'))}`)
} finally {
  await browser.close()
  await cluster.close()
}
