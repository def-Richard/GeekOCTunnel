"""Stage the Intel app, vendoring the Qt/OpenConnect dylib dependency closure."""
import plistlib
import re
import shutil
import subprocess
import sys
from pathlib import Path
from notices import collect

stage, native, sdk, openconnect, gui, session = map(Path, sys.argv[1:])
desktop = Path(__file__).resolve().parents[1]
app = stage / 'Applications/GeekOCTunnel.app'
contents = app / 'Contents'
binaries = contents / 'MacOS'
libs = contents / 'Frameworks'
resources = contents / 'Resources'
for directory in (binaries, libs, resources):
    directory.mkdir(parents=True, exist_ok=True)
shutil.copytree(desktop / 'frontend/dist', resources / 'web', dirs_exist_ok=True)
version = (desktop / 'macos/VERSION').read_text().strip()
with (contents / 'Info.plist').open('wb') as f:
    plistlib.dump(dict(CFBundleIdentifier='io.github.def-richard.geekoctunnel.macos',
                       CFBundleName='GeekOCTunnel', CFBundlePackageType='APPL',
                       CFBundleExecutable='GeekOCTunnel', CFBundleIconFile='AppIcon',
                       CFBundleVersion=version, CFBundleShortVersionString=version,
                       NSHighResolutionCapable=True), f)

def output(*args):
    return subprocess.check_output(args, text=True)

seen = set()
def bundle(src, dst, library=False):
    if dst in seen:
        return
    seen.add(dst)
    shutil.copyfile(src, dst)
    dst.chmod(0o755)
    mods = ['-id', '@rpath/' + dst.name] if library else []
    deps = output('otool', '-L', src).splitlines()[1 + int(library):]
    for line in deps:
        dep = line.strip().split(' (compatibility version')[0]
        if dep.startswith(('/usr/lib/', '/System/Library/')):
            continue
        basename = Path(dep).name
        source = sdk / 'lib' / basename
        if not source.is_file():
            raise ValueError(f'Missing dependency {dep} of {src}')
        bundle(source, libs / basename, True)
        mods.extend(['-change', dep, ('@loader_path/' if library else '@executable_path/../Frameworks/') + basename])
    for rpath in re.findall(r'cmd LC_RPATH\s+cmdsize \d+\s+path (.*?) \(offset', output('otool', '-l', src)):
        mods.extend(['-delete_rpath', rpath])
    if mods:
        subprocess.run(['install_name_tool', *mods, dst], check=True)
    subprocess.run(['codesign', '--force', '-s', '-', dst], check=True)

for name in ('geekoctunnel-core', 'geekoctunnel-bridge'):
    bundle(native / name, binaries / name)
core = binaries / 'geekoctunnel-core'
subprocess.run(['codesign', '--force', '-s', '-', '--options', 'runtime', '--entitlements',
                desktop / 'macos/core.entitlements', core], check=True)
bundle(openconnect, libs / 'libopenconnect.5.dylib', True)
bundle(session, libs / session.name, True)
shutil.copy2(gui, binaries / 'GeekOCTunnel')
helper = stage / 'Library/PrivilegedHelperTools/io.github.def-richard.geekoctunnel.helper'
helper.parent.mkdir(parents=True, exist_ok=True)
shutil.copy2(native / 'geekoctunnel-helper', helper)
subprocess.run(['codesign', '--force', '-s', '-', helper],check=True)
icons = stage.parent / 'GeekOCTunnel.iconset'
icons.mkdir(exist_ok=True)
for size in [16, 32, 128, 256, 512]:
    for scale in [1, 2]:
        px = str(size * scale)
        path = icons / f'icon_{size}x{size}{"@2x" if scale == 2 else ""}.png'
        subprocess.run(['sips', '-z', px, px, desktop / 'frontend/src-tauri/icons/icon.png', '--out', path],check=True,stdout=subprocess.DEVNULL)
subprocess.run(['iconutil','-c','icns',icons,'-o',resources/'AppIcon.icns'],check=True)
collect(resources, desktop, sdk, openconnect, libs)
subprocess.run(['codesign','--force','-s','-',app],check=True)
subprocess.run(['codesign','--verify','--deep','--strict',app],check=True)

signature = subprocess.check_output(['codesign', '-dvvv', core], stderr=subprocess.STDOUT, text=True)
cdhash = re.search(r'^CDHash=([a-f0-9]{40})$', signature, re.MULTILINE).group(1)
label = helper.name
daemon = stage / 'Library/LaunchDaemons' / (label + '.plist')
daemon.parent.mkdir(exist_ok=True)
with daemon.open('wb') as f:
    plistlib.dump(dict(Label=label, ProgramArguments=[
        '/Library/PrivilegedHelperTools/' + label, f'cdhash H"{cdhash}"'],
        Sockets=dict(Control=dict(SockPathName='/private/var/run/io.github.def-richard.geekoctunnel.sock',
                                  SockPathMode=0o666))), f)
