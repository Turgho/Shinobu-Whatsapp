#!/bin/bash
set -e
mkdir -p bin

# Versões fixas: com "latest" cada setup podia trazer um binário
# diferente do que foi testado (e deno + yt-dlp precisam combinar).
YTDLP_VERSION="2025.09.25"
DENO_VERSION="2.4.3"

echo "Instalando yt-dlp ${YTDLP_VERSION}..."
curl -L -o bin/yt-dlp \
    "https://github.com/yt-dlp/yt-dlp/releases/download/${YTDLP_VERSION}/yt-dlp_linux"
chmod +x bin/yt-dlp

# Deno — runtime JS obrigatório para os desafios EJS do YouTube (yt-dlp-ejs).
# O binário oficial yt-dlp_linux já embute os scripts; só o runtime é exigido.
# Mínimo suportado pelo yt-dlp: deno >= 2.3.0.
echo "Instalando deno..."
if ! command -v unzip >/dev/null 2>&1; then
    echo "ERRO: 'unzip' ausente (instale: sudo pacman -S unzip)" >&2
    exit 1
fi
curl -fsSL -o /tmp/deno.zip \
    "https://github.com/denoland/deno/releases/download/v${DENO_VERSION}/deno-x86_64-unknown-linux-gnu.zip"
unzip -p /tmp/deno.zip > bin/deno
chmod +x bin/deno
rm -f /tmp/deno.zip

# ffmpeg estático (johnvansickle sempre serve o latest)
echo "Instalando ffmpeg..."
wget -q https://johnvansickle.com/ffmpeg/releases/ffmpeg-release-amd64-static.tar.xz
tar -xf ffmpeg-release-amd64-static.tar.xz
cp ffmpeg-*-static/ffmpeg bin/
chmod +x bin/ffmpeg
rm -rf ffmpeg-*-static ffmpeg-release-amd64-static.tar.xz

# webpmux (resolve latest via GitHub API)
echo "Instalando webpmux..."
WEBP_VERSION=$(curl -s https://api.github.com/repos/webmproject/libwebp/tags \
    | grep '"name"' | head -1 | grep -oP '(?<=v)[0-9]+\.[0-9]+\.[0-9]+')
WEBP_URL="https://storage.googleapis.com/downloads.webmproject.org/releases/webp/libwebp-${WEBP_VERSION}-linux-x86-64.tar.gz"
echo "Versão libwebp: ${WEBP_VERSION}"
wget -q "$WEBP_URL"
tar -xf "libwebp-${WEBP_VERSION}-linux-x86-64.tar.gz"
cp "libwebp-${WEBP_VERSION}-linux-x86-64/bin/webpmux" bin/
chmod +x bin/webpmux
rm -rf "libwebp-${WEBP_VERSION}-linux-x86-64" "libwebp-${WEBP_VERSION}-linux-x86-64.tar.gz"

# bgutil-ytdlp-pot-provider — servidor + plugin PO Token (corrige HTTP 403
# do YouTube no !play). Plugin e servidor devem estar na MESMA versão.
BGUTIL_VERSION="2.0.2"
echo "Instalando bgutil-ytdlp-pot-provider ${BGUTIL_VERSION}..."
if ! command -v npm >/dev/null 2>&1; then
    echo "ERRO: 'npm' ausente (necessário p/ dependências do servidor PO Token)" >&2
    exit 1
fi

# Plugin (zip no formato que o yt-dlp carrega via --plugin-dirs).
mkdir -p bin/yt-dlp-plugins
curl -fsSL -o bin/yt-dlp-plugins/bgutil-ytdlp-pot-provider.zip \
    "https://github.com/Brainicism/bgutil-ytdlp-pot-provider/releases/download/${BGUTIL_VERSION}/bgutil-ytdlp-pot-provider.zip"

# Servidor (diretório server/ do repositório na mesma tag).
rm -rf bin/bgutil-pot-server
mkdir -p bin/bgutil-pot-server
curl -fsSL -o /tmp/bgutil-server.tar.gz \
    "https://github.com/Brainicism/bgutil-ytdlp-pot-provider/archive/refs/tags/${BGUTIL_VERSION}.tar.gz"
tar -xzf /tmp/bgutil-server.tar.gz -C /tmp
cp -r "/tmp/bgutil-ytdlp-pot-provider-${BGUTIL_VERSION}/server/." bin/bgutil-pot-server/
rm -rf "/tmp/bgutil-ytdlp-pot-provider-${BGUTIL_VERSION}" /tmp/bgutil-server.tar.gz

# Dependências de runtime: npm ci --omit=dev (mesmo caminho do Dockerfile
# oficial). O node_modules clássico gerado aqui não tem symlinks — sobrevive
# ao ZIP de deploy (o layout do `deno install` usa centenas de symlinks).
(cd bin/bgutil-pot-server && npm ci --omit=dev --no-audit --no-fund)

echo "Concluído:"
bin/yt-dlp --version
bin/ffmpeg -version | head -1
bin/webpmux -version
if [ -f bin/bgutil-pot-server/node_modules/canvas/build/Release/canvas.node ]; then
    echo "bgutil-pot-server ${BGUTIL_VERSION}: ok (canvas pré-compilado)"
else
    echo "ERRO: canvas pré-compilado ausente — servidor PO Token não vai funcionar" >&2
    exit 1
fi
