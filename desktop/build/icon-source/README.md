# Cubby's icon

`cubby.svg` is the full icon and `glyph.svg` is the shelf on its own. To change the icon, edit these, then regenerate the platform files from `desktop/`:

```sh
# appicon.png: the full icon at 1024×1024 with a transparent background
"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" --headless=new --hide-scrollbars \
  --default-background-color=00000000 --window-size=1024,1024 \
  --screenshot="$PWD/build/appicon.png" "file://$PWD/build/icon-source/cubby.svg"
cp build/icon-source/glyph.svg build/appicon.icon/Assets/cubby_glyph.svg
wails3 task common:generate:icons   # icons.icns, icon.ico, and the macOS 26 Assets.car
cp build/icon-source/cubby.svg frontend/public/cubby.svg
```
