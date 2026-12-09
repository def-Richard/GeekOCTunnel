"""Collect notices for the libraries used in the Intel package."""
import json
import shutil
import subprocess
from pathlib import Path


def copy_licenses(source, destination):
    destination.mkdir(parents=True, exist_ok=True)
    for item in source.iterdir():
        if item.is_file() and item.name.upper().startswith(('LICENSE', 'COPYING', 'NOTICE', 'COPYRIGHT')):
            shutil.copyfile(item, destination / item.name)


def collect(resources, desktop, sdk, openconnect, libraries):
    notices = resources / 'Licenses'
    notices.mkdir()
    shutil.copyfile(desktop.parent / 'THIRD_PARTY_NOTICES.md', notices / 'THIRD_PARTY_NOTICES.md')
    shutil.copyfile(desktop.parent / 'LICENSE', notices / 'GeekOCTunnel-LICENSE')
    copy_licenses(openconnect.resolve().parent.parent, notices / 'OpenConnect')
    copy_licenses(desktop / 'frontend/node_modules/lucide', notices / 'lucide')
    copy_licenses(desktop / 'frontend/node_modules/@tauri-apps/api', notices / 'tauri-api')
    go = subprocess.check_output(['go', 'list', '-m', '-f', '{{if not .Main}}{{.Dir}}{{end}}', 'all'],
                                 cwd=desktop / 'macos', text=True)
    for directory in go.splitlines():
        if directory:
            source = Path(directory)
            copy_licenses(source, notices / source.name)
    metadata = json.loads(subprocess.check_output(['cargo', 'metadata', '--format-version=1', '--locked',
                          '--filter-platform', 'x86_64-apple-darwin'], cwd=desktop / 'macos/session'))
    for package in metadata['packages']:
        if package['source']:
            copy_licenses(Path(package['manifest_path']).parent, notices / (package['name'] + '-' + package['version']))
    names = {'lib/' + lib.name for lib in libraries.iterdir()}
    for path in sorted((sdk / 'conda-meta').glob('*.json')):
        record = json.loads(path.read_text())
        if names.intersection(record['files']):
            source = Path(record['link']['source']) / 'info/licenses'
            if source.is_dir():
                shutil.copytree(source, notices / (record['name'] + '-' + record['version']), dirs_exist_ok=True)
