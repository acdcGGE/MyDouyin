#!/usr/bin/env bash
# MyDouyin Linux release builder — one-shot for all 3 arches, both formats.
#
# 踩过的坑（别删，这些注释就是脚本存在的理由）：
#   1. tar 打包手工 pkg 时路径会带 ./ 前缀（./.PKGINFO），pacman 用精确
#      路径匹配找不到 .PKGINFO/.MTREE → 必须用 --transform='s,^\./,,' 剥掉。
#   2. 手工 pkg 没 .desktop → 应用菜单里找不到。务必 install -D 到
#      usr/share/applications/mydouyin.desktop。
#   3. 手工 pkg 没 icon → 应用面板空白图标。务必 install icon.png 到
#      usr/share/icons/hicolor/512x512/apps/mydouyin.png。
#   4. 手工 pkg 没 MTREE → pacman 报"缺少元数据"。必须用 bsdtar 从 pkgroot
#      生成；MTREE 文件不能放在 pkgroot 里一起打包（会触发
#      "Can't add archive to itself"），所以必须先在外面生成再拷进去。
#   5. .PKGINFO 里 depend 是**单数**！写成 depends 会被 pacman 当成未知
#      字段丢弃。
#   6. makepkg 能跑 foreign arch，但 foreign arch 不认本机构建环境
#      (No package 'glibc' found for aarch64) → 所以 x86_64 用 makepkg，
#      aarch64/loong64 手工打 + fakeroot MTREE。
#   7. makepkg 需要 md5sums 数组，否则跳过 source → 找不到二进制。
#   8. fakeroot 必须开着才能让 MTREE 里 owner 正确，否则 pacman 警告。
#   9. deb 包里 ar rcs 参数顺序：debian-binary control.tar.gz data.tar.gz，
#      顺序错 dpkg 不认。
#  9b. control.tar.gz 里必须是 ./control（根级），不能把 DEBIAN/ 目录整个
#      塞进去。debian 规范只认归档根目录下的 control，DEBIAN/control 会被
#      当成未知文件。dpkg-deb -I / dpkg -i 都会忽略它。
#  10. 播放依赖 GStreamer 解码插件（qtdemux / avdec_h264 / avdec_h265）。
#      只声明 gstreamer 不够 —— gst-libav 与 good/bad/ugly 必须全列进
#      depend，否则装完包点视频就报"视频解码失败 / 无法播放"。
#
# 用法：从仓库根目录
#   ./scripts/release-linux.sh                    # 全量
#   ./scripts/release-linux.sh --arch amd64      # 只打 amd64
#   ./scripts/release-linux.sh --skip-build      # 只打包（二进制已存在）

set -euo pipefail

# === 参数 ===
SKIP_BUILD=false
ONLY_ARCH=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --skip-build) SKIP_BUILD=true; shift ;;
    --arch) ONLY_ARCH="$2"; shift 2 ;;
    *) echo "未知参数: $1"; exit 1 ;;
  esac
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SRC="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$SRC"

export PATH="$HOME/sdk/go/bin:$PATH"
export GOPROXY="https://goproxy.cn,direct"

VER="$(python3 -c "import json; print(json.load(open('mygo.json'))['version'])" 2>/dev/null || echo "0.0.0")"
PKGREL="${PKGREL:-1}"
OUT_DIR="${OUT_DIR:-/tmp/mydouyin-release}"
mkdir -p "$OUT_DIR"

# 运行库依赖 —— 解码链必须完整，缺插件会"画面出得来但播不动"
ARCH_DEPENDS=('glibc' 'gtk3' 'webkit2gtk-4.1' 'gstreamer' \
              'gst-plugins-base' 'gst-plugins-good' 'gst-plugins-bad' \
              'gst-plugins-ugly' 'gst-libav')
DEB_DEPS='libc6 (>= 2.31), libgtk-3-0 (>= 3.24), libwebkit2gtk-4.1-0, gstreamer1.0-plugins-base, gstreamer1.0-plugins-good, gstreamer1.0-plugins-bad, gstreamer1.0-plugins-ugly, gstreamer1.0-libav'

ICON_SRC="$SRC/resources/icon.png"
DESKTOP_SRC="$SRC/scripts/mydouyin.desktop"
if [[ ! -f "$DESKTOP_SRC" ]]; then
  cat > "$DESKTOP_SRC" <<'EOF'
[Desktop Entry]
Type=Application
Name=MyDouyin
Comment=多平台视频客户端
Exec=mydouyin
Icon=mydouyin
Terminal=false
Categories=AudioVideo;Video;Player;
EOF
fi

echo "=============================================="
echo " MyDouyin Linux release v$VER"
echo " src: $SRC"
echo " out: $OUT_DIR"
echo "=============================================="

# ============================================================
# [1] 构建二进制
# ============================================================
ARCHES=(
  "amd64  amd64  x86_64    1"
  "arm64  arm64  aarch64   0"
  "loong64 loong64 loong64 0"
)

if [[ "$SKIP_BUILD" == "false" ]]; then
  echo ""
  echo "=== [1/3] 构建二进制 ==="
  for row in "${ARCHES[@]}"; do
    set -- $row
    local_bin=$1 local_arch=$2 pkg_arch=$3 cgo=$4
    if [[ -n "$ONLY_ARCH" && "$ONLY_ARCH" != "$local_arch" ]]; then continue; fi
    echo ""
    echo "-- $local_arch (CGO=$cgo) --"
    CGO_ENABLED=$cgo GOOS=linux GOARCH=$local_arch \
      go build -ldflags "-s -w" -o "$OUT_DIR/mydouyin_$local_arch" .
    ls -lh "$OUT_DIR/mydouyin_$local_arch"
  done
fi

# ============================================================
# [2] deb 包 (3 arches)
# ============================================================
echo ""
echo "=== [2/3] deb 包 ==="
for row in "${ARCHES[@]}"; do
  set -- $row
  local_bin=$1 local_arch=$2 pkg_arch=$3
  if [[ -n "$ONLY_ARCH" && "$ONLY_ARCH" != "$local_arch" ]]; then continue; fi
  [[ ! -f "$OUT_DIR/mydouyin_$local_arch" ]] && { echo "二进制缺失: $local_arch"; continue; }

  rm -rf "$OUT_DIR/deb-$local_arch"
  mkdir -p "$OUT_DIR/deb-$local_arch/control-root" \
           "$OUT_DIR/deb-$local_arch/usr/bin" \
           "$OUT_DIR/deb-$local_arch/usr/share/applications" \
           "$OUT_DIR/deb-$local_arch/usr/share/icons/hicolor/512x512/apps"

  cp "$OUT_DIR/mydouyin_$local_arch" "$OUT_DIR/deb-$local_arch/usr/bin/mydouyin"
  cp "$ICON_SRC" "$OUT_DIR/deb-$local_arch/usr/share/icons/hicolor/512x512/apps/mydouyin.png"
  cp "$DESKTOP_SRC" "$OUT_DIR/deb-$local_arch/usr/share/applications/mydouyin.desktop"
  chmod 0755 "$OUT_DIR/deb-$local_arch/usr/bin/mydouyin"
  chmod 0644 "$OUT_DIR/deb-$local_arch/usr/share/icons/hicolor/512x512/apps/mydouyin.png"
  chmod 0644 "$OUT_DIR/deb-$local_arch/usr/share/applications/mydouyin.desktop"

  DEPS="Depends: $DEB_DEPS"

  cat > "$OUT_DIR/deb-$local_arch/control-root/control" <<EOF
Package: mydouyin
Version: $VER-$PKGREL
Section: video
Priority: optional
Architecture: $local_arch
$DEPS
Maintainer: MyDouyin <acdcgge@users.noreply.github.com>
Description: MyDouyin — multi-platform video client
 抖音 / AcFun / 红果 / 人人影视 / MyTV / YouTube / B站 播放器
EOF

  echo "2.0" > "$OUT_DIR/deb-$local_arch/debian-binary"
  # control.tar.gz 必须是 ./control 在归档根级（不是 DEBIAN/control）。
  # 用独立 control-root 目录，-C 进去只打 control 文件本身。
  tar czf "$OUT_DIR/deb-$local_arch/control.tar.gz" -C "$OUT_DIR/deb-$local_arch/control-root" ./control
  tar czf "$OUT_DIR/deb-$local_arch/data.tar.gz"    -C "$OUT_DIR/deb-$local_arch" usr
  OUT_FILE="$OUT_DIR/mydouyin_${VER}-${PKGREL}_${local_arch}.deb"
  rm -f "$OUT_FILE"
  # ar 顺序：debian-binary control.tar.gz data.tar.gz — 不能乱
  ar rcs "$OUT_FILE" \
    "$OUT_DIR/deb-$local_arch/debian-binary" \
    "$OUT_DIR/deb-$local_arch/control.tar.gz" \
    "$OUT_DIR/deb-$local_arch/data.tar.gz"
  rm -rf "$OUT_DIR/deb-$local_arch"
  ls -lh "$OUT_FILE"
done

# ============================================================
# [3] Arch pkg (x86_64 用 makepkg, foreign arch 手工)
# ============================================================
echo ""
echo "=== [3/3] Arch pkg ==="

# hand_build_arch <local_bin_suffix> <pkg_arch>
#
# 手工打 pkg。macOS / 某些容器里的 makepkg 会报 "fakeroot: nested operation
# not yet supported"（fakeroot 拒绝二次进入），这条路径只用一次 fakeroot，
# 所以既能打 foreign arch，也能顶替失败的 makepkg。
hand_build_arch() {
  local local_arch=$1 pkg_arch=$2
  echo ""
  echo "-- $pkg_arch (hand-build + fakeroot) --"
  rm -rf "$OUT_DIR/arch-$pkg_arch"
  mkdir -p "$OUT_DIR/arch-$pkg_arch/pkg/usr/bin" \
           "$OUT_DIR/arch-$pkg_arch/pkg/usr/share/icons/hicolor/512x512/apps" \
           "$OUT_DIR/arch-$pkg_arch/pkg/usr/share/applications"

  cp "$OUT_DIR/mydouyin_$local_arch" "$OUT_DIR/arch-$pkg_arch/pkg/usr/bin/mydouyin"
  cp "$ICON_SRC" "$OUT_DIR/arch-$pkg_arch/pkg/usr/share/icons/hicolor/512x512/apps/mydouyin.png"
  cp "$DESKTOP_SRC" "$OUT_DIR/arch-$pkg_arch/pkg/usr/share/applications/mydouyin.desktop"
  chmod 0755 "$OUT_DIR/arch-$pkg_arch/pkg/usr/bin/mydouyin"
  chmod 0644 "$OUT_DIR/arch-$pkg_arch/pkg/usr/share/icons/hicolor/512x512/apps/mydouyin.png"
  chmod 0644 "$OUT_DIR/arch-$pkg_arch/pkg/usr/share/applications/mydouyin.desktop"
  find "$OUT_DIR/arch-$pkg_arch/pkg" -type d -exec chmod 0755 {} \;

  # 依赖行在 fakeroot 外层展开，避免内部 heredoc 拿不到数组
  local dep_block=""
  for d in "${ARCH_DEPENDS[@]}"; do dep_block+="depend = ${d}"$'\n'; done

  # MTREE 必须在 pkgroot 外面生成（不能把 MTREE 自己也塞进 MTREE 里），
  # 然后拷进去。fakeroot 保证 owner/权限正确。
  fakeroot bash -c "
    cd '$OUT_DIR/arch-$pkg_arch'

    cat > pkg/.PKGINFO <<PKGEOF
pkgname = mydouyin
pkgver = $VER-$PKGREL
pkgdesc = 多平台视频客户端
url = https://github.com/acdcGGE/MyDouyin
builddate = \$(date +%s)
packager = MyDouyin <acdcgge@users.noreply.github.com>
size = \$(du -sb pkg | cut -f1)
arch = $pkg_arch
license = MIT
${dep_block}PKGEOF

    cat > pkg/.BUILDINFO <<BEOF
format = 2
pkgname = mydouyin
pkgbase = mydouyin
pkgver = $VER-$PKGREL
pkgarch = $pkg_arch
pkgbuild_sha256sum = abc123
builddate = \$(date +%s)
buildenv = full
options = strip !debug !lto
BEOF

    mkdir -p tmptree && cd pkg
    bsdtar -cf ../tmptree/.MTREE \
      --format=mtree \
      --options='!all,use-set,type,uid,gid,mode,size,link,time' .
    cd .. && cp tmptree/.MTREE pkg/.MTREE && rm -rf tmptree
  "

  local out_file="$OUT_DIR/mydouyin-$VER-$PKGREL-$pkg_arch.pkg.tar.zst"
  rm -f "$out_file"
  cd "$OUT_DIR/arch-$pkg_arch/pkg"
  # 关键：--transform='s,^\./,,' 把 archive 根的 ./ 剥掉，否则 pacman 认不出 .PKGINFO
  tar --zstd --transform='s,^\./,,' -cf "$out_file" .
  cd "$OUT_DIR"
  rm -rf "$OUT_DIR/arch-$pkg_arch"
  ls -lh "$out_file"
}

# --- x86_64 (makepkg) ---
if [[ -z "$ONLY_ARCH" || "$ONLY_ARCH" == "amd64" ]]; then
  echo ""
  echo "-- x86_64 (makepkg) --"
  rm -rf /tmp/mypkgbuild && mkdir /tmp/mypkgbuild
  cp "$OUT_DIR/mydouyin_amd64" /tmp/mypkgbuild/
  cp "$ICON_SRC" /tmp/mypkgbuild/icon.png
  cp "$DESKTOP_SRC" /tmp/mypkgbuild/mydouyin.desktop
  md5_bin=$(md5sum /tmp/mypkgbuild/mydouyin_amd64 | awk '{print $1}')
  md5_icon=$(md5sum /tmp/mypkgbuild/icon.png       | awk '{print $1}')
  md5_desk=$(md5sum /tmp/mypkgbuild/mydouyin.desktop | awk '{print $1}')

  # heredoc 里 "${ARR[@]}" 会被拼成单个带空格的字符串，makepkg 会报
  # "depends 包含无效字符"。先拼成 'a' 'b' 'c' 形式再注入。
  ARCH_DEP_PKG=""
  for d in "${ARCH_DEPENDS[@]}"; do ARCH_DEP_PKG+="'${d}' "; done

  cat > /tmp/mypkgbuild/PKGBUILD <<EOF
pkgname=mydouyin
pkgver=$VER
pkgrel=$PKGREL
pkgdesc='多平台视频客户端 — 抖音/AcFun/红果/人人影视/MyTV/YouTube/B站'
arch=('x86_64')
url='https://github.com/acdcGGE/MyDouyin'
license=('MIT')
depends=($ARCH_DEP_PKG)
source=('mydouyin_amd64' 'icon.png' 'mydouyin.desktop')
md5sums=('$md5_bin' '$md5_icon' '$md5_desk')
package() {
  install -D -m 0755 "\${srcdir}/mydouyin_amd64"  "\${pkgdir}/usr/bin/mydouyin"
  install -D -m 0644 "\${srcdir}/icon.png"       "\${pkgdir}/usr/share/icons/hicolor/512x512/apps/mydouyin.png"
  install -D -m 0644 "\${srcdir}/mydouyin.desktop" "\${pkgdir}/usr/share/applications/mydouyin.desktop"
}
EOF
  cd /tmp/mypkgbuild
  if makepkg -sf --noconfirm 2>&1 | tail -5 && compgen -G 'mydouyin-*.pkg.tar.zst' >/dev/null; then
    mv mydouyin-*.pkg.tar.zst "$OUT_DIR/"
  else
    # 有的环境 fakeroot 不允许二次进入（makepkg: nested operation not yet
    # supported），别让整条发布链断在这里：退回一次 fakeroot 的手工打包。
    echo "  ⚠ makepkg 失败（见上），退回手工打包"
    cd "$OUT_DIR" && rm -rf /tmp/mypkgbuild
    hand_build_arch amd64 x86_64
  fi
  cd "$OUT_DIR" && rm -rf /tmp/mypkgbuild
fi

# --- aarch64 / loong64 (手工 + fakeroot) ---
for row in "${ARCHES[@]}"; do
  set -- $row
  local_bin=$1 local_arch=$2 pkg_arch=$3
  [[ "$pkg_arch" == "x86_64" ]] && continue  # 上面 makepkg 已经做了
  if [[ -n "$ONLY_ARCH" && "$ONLY_ARCH" != "$local_arch" ]]; then continue; fi
  [[ ! -f "$OUT_DIR/mydouyin_$local_arch" ]] && { echo "二进制缺失: $local_arch"; continue; }
  hand_build_arch "$local_arch" "$pkg_arch"
done

# ============================================================
# [4] 验证 + SHA256SUMS
# ============================================================
echo ""
echo "=== [4/4] 验证 ==="
all_ok=true
shopt -s nullglob
for f in "$OUT_DIR"/*.pkg.tar.zst; do
  name=$(basename "$f")
  # 解压到 tmpdir 直接检查文件存在性，绕开 pipefail + grep 误伤
  chk=$(mktemp -d)
  zstd -d -c "$f" | tar -xf - -C "$chk" 2>/dev/null || true
  if [[ ! -f "$chk/.PKGINFO"   ]] || ! head -1 "$chk/.PKGINFO" 2>/dev/null; then
    echo "  ❌ $name: .PKGINFO 读不到（tar 路径可能带 ./ 前缀）"
    all_ok=false
  fi
  if [[ ! -f "$chk/.BUILDINFO" ]] || [[ ! -f "$chk/.MTREE" ]]; then
    echo "  ❌ $name: .BUILDINFO/.MTREE 缺失"
    all_ok=false
  fi
  for need in "usr/bin/mydouyin" "usr/share/applications/mydouyin.desktop" "usr/share/icons/hicolor/512x512/apps/mydouyin.png"; do
    if [[ ! -e "$chk/$need" ]]; then
      echo "  ❌ $name: $need 缺失"
      all_ok=false
    fi
  done
  rm -rf "$chk"
done
shopt -u nullglob

if [[ "$all_ok" == "false" ]]; then
  echo ""
  echo "⚠️  包有问题，中止。别上传！"
  exit 1
fi

echo "  ✅ 所有 pkg 结构正确"

# SHA256SUMS 只放 release artifact
( cd "$OUT_DIR" && sha256sum *.deb *.pkg.tar.zst > SHA256SUMS )
echo ""
echo "=== 最终产物 ==="
ls -lh "$OUT_DIR/SHA256SUMS" "$OUT_DIR"/*.deb "$OUT_DIR"/*.pkg.tar.zst

echo ""
echo "全部完成 ✅"
echo "scp 示例："
echo "  scp $OUT_DIR/*.pkg.tar.zst $OUT_DIR/*.deb $OUT_DIR/SHA256SUMS yuri@192.168.2.7:~/mydouyin-release/"
