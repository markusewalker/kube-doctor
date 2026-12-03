import { writeFileSync } from 'node:fs'

writeFileSync(new URL('../../internal/webui/dist/.gitkeep', import.meta.url), '')
