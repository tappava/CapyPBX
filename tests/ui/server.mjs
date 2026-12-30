// Starts a fresh PBX for the UI tests: empty data folder, test ports.
import { spawn } from 'node:child_process';
import { mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const data = join(here, '.data');
rmSync(data, { recursive: true, force: true });
mkdirSync(data, { recursive: true });
writeFileSync(join(data, 'capypbx.json'), JSON.stringify({
  http: { listen: '127.0.0.1:28080' },
  sip: { listen: '127.0.0.1:25060' },
  rtp: { port_min: 41000, port_max: 41099 },
}, null, 2));

const child = spawn('go', ['run', './cmd/capypbx', '-data', data], {
  cwd: join(here, '..', '..'), stdio: 'inherit',
});
const stop = () => child.kill();
process.on('SIGINT', stop);
process.on('SIGTERM', stop);
child.on('exit', (code) => process.exit(code ?? 0));
