# Builds the checkout this file is in, not a downloaded release.
# Based on the AUR package by Mario Oenning <mo-son at mailbox dot org>

pkgname=pacseek
pkgver=1.8.7
pkgrel=1
pkgdesc='A terminal user interface for searching and installing Arch Linux packages'
arch=('x86_64')
url='https://github.com/hiten011/pacseek'
license=('MIT')
depends=('pacman')
makedepends=('git' 'go')
optdepends=('yay: default command for installing / removing packages'
            'xdg-utils: open URL on click support'
            'fakeroot: display upgrades support')
conflicts=('pacseek-bin' 'pacseek-git')
options=('!debug')

# The commit count goes up with every merge, so pacman sees a newer version
pkgver() {
  cd "$startdir"
  echo "1.8.7.r$(git rev-list --count HEAD)"
}

build() {
  cd "$startdir"
  export CGO_CPPFLAGS="${CPPFLAGS}"
  export CGO_CFLAGS="${CFLAGS}"
  export CGO_CXXFLAGS="${CXXFLAGS}"
  export CGO_LDFLAGS="${LDFLAGS}"
  export GOFLAGS="-buildmode=pie -trimpath -ldflags=-linkmode=external -mod=readonly -modcacherw"

  go build -o "$srcdir/$pkgname" .
}

package() {
  cd "$startdir"

  install -Dm755 "$srcdir/$pkgname" "$pkgdir/usr/bin/$pkgname"
  install -Dm644 LICENSE "$pkgdir/usr/share/licenses/$pkgname/LICENSE"
  install -Dm644 "assets/$pkgname.desktop" "$pkgdir/usr/share/applications/org.moson.$pkgname.desktop"
  install -Dm644 "assets/$pkgname.png" "$pkgdir/usr/share/icons/hicolor/256x256/apps/$pkgname.png"
  install -Dm644 "doc/$pkgname.1" "$pkgdir/usr/share/man/man1/$pkgname.1"
}
