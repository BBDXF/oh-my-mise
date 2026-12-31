Copy of github.com/webview/webview_go (MIT, see LICENSE) at 6173450d4dd6 with one change: the Linux pkg-config
name is webkit2gtk-4.1 (4.0 is no longer packaged by current Debian/Ubuntu/Arch/Fedora). The bundled webview.h loads
the webkit symbols at run time, so both API generations work.
