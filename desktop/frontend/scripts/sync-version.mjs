import { readFileSync, writeFileSync } from 'node:fs';

const root = new URL('../../../', import.meta.url);
const read = file => readFileSync(new URL(file, root), 'utf8');
const android = /^VERSION_NAME=(\d+\.\d+\.\d+)\s*$/m.exec(read('version.properties'))?.[1];
if (!android) throw new Error('Missing Android VERSION_NAME');
const desktop = JSON.parse(read('desktop/frontend/package.json')).version;
if (!/^\d+\.\d+\.\d+$/.test(desktop)) throw new Error('Invalid desktop version');
// A desktop-only hotfix may lead Android until the next shared release.
const version = [android, desktop].sort((a,b) => {
  const left=a.split('.').map(Number), right=b.split('.').map(Number);
  return left[0]-right[0] || left[1]-right[1] || left[2]-right[2];
}).at(-1);

for (const [file, pattern] of [
  ['desktop/frontend/package.json', /("name": "geekoctunnel-desktop",\s*"version": ")[^"]+/],
  ['desktop/frontend/package-lock.json', /("name": "geekoctunnel-desktop",\s*"version": ")[^"]+/g],
  ['desktop/frontend/src-tauri/tauri.conf.json', /("version": ")[^"]+/],
  ['desktop/frontend/src-tauri/tauri.conf.json', /("title": "GeekOCTunnel )[\d.]+/],
  ['desktop/frontend/src-tauri/Cargo.toml', /(name = "geekoctunnel"\s+version = ")[^"]+/],
  ['desktop/frontend/src-tauri/Cargo.lock', /(name = "geekoctunnel"\s+version = ")[^"]+/],
  ['desktop/CMakeLists.txt', /(project\(GeekOCTunnelDesktop VERSION )[\d.]+/],
]) {
  const original = read(file);
  if (!pattern.test(original)) throw new Error('Version field missing in ' + file);
  const updated = original.replace(pattern, (_, prefix) => prefix + version);
  if (updated !== original) writeFileSync(new URL(file, root), updated);
}
