import { readFileSync, writeFileSync } from 'node:fs';

const root = new URL('../../../', import.meta.url);
const read = file => readFileSync(new URL(file, root), 'utf8');
const version = /^VERSION_NAME=(\d+\.\d+\.\d+)\s*$/m.exec(read('version.properties'))?.[1];
if (!version) throw new Error('Missing Android VERSION_NAME');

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
