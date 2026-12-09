"""Remove the eager WebKit load from the pinned MyGo Darwin backend for native-only windows."""
import sys
from pathlib import Path

source = Path(sys.argv[1])
text = source.read_text()
load = '\t\tlibWebKit = mustDlopen("/System/Library/Frameworks/WebKit.framework/WebKit")\n'
if text.count(load) != 1:
    raise RuntimeError('Review WebKit initialization in this MyGo version')
source.write_text(text.replace(load, ''))
