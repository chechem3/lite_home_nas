#!/usr/bin/env bash
# 板端：安装并配置 Web 应用 nasweb。可重复执行：已是目标状态时不做改动，最后报告“无需改动”。
#
# 做的事：校验并安装程序、建运行账号、签 CA 和服务器证书、写配置、注册并启动服务、自检。
#
# 用法：
#   一般由电脑端的 board/apply.sh webapp 调用：程序文件路径由参数给出，
#   登录账号、密码和校验值经标准输入送入（每行一个 变量=值）；
#   也可在板子上手工运行：sudo -n bash 30-webapp.sh ~/nasweb-upload/nasweb.new（按提示输入）。
set -euo pipefail

app=nasweb
bin=/usr/local/bin/nasweb
conf_dir=/etc/nasweb
cert_dir=$conf_dir/certs
data_dir=/var/lib/nasweb
share_dir=/srv/nas/share
trash_dir=/srv/nas/.trash
trash_on_disk=0    # 1 表示根目录是挂好的硬盘，回收站也在硬盘上
run_user=nasweb
share_group=nas
http_addr=:80
https_addr=:443
cert_days=825       # 苹果规定：用户自己装的 CA 签发的服务器证书有效期不能超过 825 天
renew_ahead_days=30 # 剩余有效期不到这么多天就重新签
upload=${1:-}
here=$(cd "$(dirname "$0")" && pwd)
changed=0
restart=0
want_san=

note() { printf '==> %s\n' "$*"; changed=1; }   # 只在确实改了东西时调用
die() { printf '错误：%s\n' "$*" >&2; exit 1; }

[ "$(id -u)" = 0 ] || die '请用 sudo 运行。'
command -v openssl >/dev/null || die '板上没有 openssl。'
command -v curl >/dev/null || die '板上没有 curl。'
command -v sha256sum >/dev/null || die '板上没有 sha256sum。'

# ---- 登录账号、密码和程序校验值 ----
# 交互运行时按提示输入；否则从标准输入读入“变量=值”各行（apply.sh 送来）
if [ -t 0 ]; then
  read -rp "登录账号名（只用于显示）[${WEB_USER:-cat}]: " answer
  WEB_USER=${answer:-${WEB_USER:-cat}}
  read -rsp '登录密码（留空则不设密码）: ' WEB_PASSWORD
  echo
  read -rp '程序文件的 sha256（留空则不校验）: ' NASWEB_SHA256
else
  . /dev/stdin
fi
[ -n "${WEB_USER:-}" ] || die '没有提供登录账号名（WEB_USER）。'
# WEB_PASSWORD 留空就是不设密码：打开页面就能用
share_dir=${SHARE_DIR:-$share_dir}
trash_dir=${TRASH_DIR:-$trash_dir}
trash_on_disk=${TRASH_ON_DISK:-$trash_on_disk}
[ -n "$upload" ] || die '没有给出程序文件的路径（第一个参数）。'
[ -f "$upload" ] || die "找不到程序文件 $upload。"
if [ -n "${NASWEB_SHA256:-}" ]; then
  actual=$(sha256sum "$upload" | awk '{print $1}')
  [ "$actual" = "$NASWEB_SHA256" ] || die "上传的程序校验不对（期望 $NASWEB_SHA256，实际 $actual）。"
fi

# Web 应用和文件共享读写同一个目录，所以要先部署过文件共享
getent group "$share_group" >/dev/null || die "板上没有用户组 $share_group：请先部署文件共享（board/apply.sh samba）。"
if [ "$trash_on_disk" = 1 ]; then
  disk_ok "$share_dir" || die "硬盘没有挂载到 $share_dir：先执行 board/apply.sh disk。"
else
  [ -d "$share_dir" ] || die "找不到共享目录 $share_dir：请先部署文件共享。"
fi

# 确认硬盘真的挂上了：先访问一次（没挂的话这一下会触发按需挂载），再看这个路径最上面一层的文件系统。
# 只用 mountpoint 判断不够：按需挂载的空壳（autofs）也算挂载点，盘不在时它照样在
disk_ok() {
  timeout 30 ls "$1" >/dev/null 2>&1 || true
  [ "$(findmnt -n -o FSTYPE "$1" 2>/dev/null | tail -n 1)" = fuseblk ]
}

# ensure_dir 目录 属主 属组 权限：不存在或归属、权限不对时就建好或改对
ensure_dir() {
  if [ ! -d "$1" ] || [ "$(stat -c '%U:%G:%a' "$1")" != "$2:$3:$4" ]; then
    note "建立目录 $1（$2:$3，权限 $4）"
    install -d -o "$2" -g "$3" -m "$4" "$1"
  fi
}

# ---- 1. 运行账号和目录 ----
if ! getent passwd "$run_user" >/dev/null; then
  note "创建运行账号 $run_user（属组 $share_group，不能用来登录）"
  useradd --system --no-create-home --gid "$share_group" --shell /usr/sbin/nologin "$run_user"
fi
ensure_dir "$data_dir" "$run_user" "$share_group" 700
ensure_dir "$conf_dir" root root 755
ensure_dir "$cert_dir" root "$share_group" 750
if [ "$trash_on_disk" = 1 ]; then
  # 回收站在硬盘上，和文件在同一个分区（删除就是改名，不搬数据）。
  # NTFS 上的属主和权限由挂载参数统一决定，建出来就行
  [ -d "$trash_dir" ] || { note "建立回收站目录 $trash_dir"; mkdir -m 0775 "$trash_dir"; }
else
  # 2775：回收站里新建的东西自动归属 nas 组，同组可写
  ensure_dir "$trash_dir" "$run_user" "$share_group" 2775
fi

# ---- 2. 程序 ----
if ! cmp -s "$upload" "$bin"; then
  note "安装程序到 $bin"
  install -o root -g root -m 0755 "$upload" "$bin"
  restart=1
fi

# ---- 3. 证书 ----
# CA：手机上装一次，以后就信任这台板子签的证书。只在没有时生成
if [ ! -s "$cert_dir/ca.crt" ] || [ ! -s "$cert_dir/ca.key" ]; then
  note '生成 CA 证书'
  umask_save=$(umask)
  umask 077
  openssl req -x509 -newkey rsa:3072 -sha256 -nodes -days 3650 \
    -subj '/CN=LubanCat NAS CA' -keyout "$cert_dir/ca.key" -out "$cert_dir/ca.crt" >/dev/null 2>&1
  umask "$umask_save"
  chmod 644 "$cert_dir/ca.crt"
  chmod 600 "$cert_dir/ca.key"
fi

# 服务器证书里要写上的名字和地址：去重后排序，方便和现有证书比对
hostname=$(hostname)
want_san=$(
  {
    printf 'DNS:localhost\nDNS:%s\nDNS:%s.local\nDNS:lubancat.local\nIP:127.0.0.1\n' "$hostname" "$hostname"
    ip -4 -o addr show scope global | awk '{print $4}' | cut -d/ -f1 | sed 's/^/IP:/'
  } | sort -u | paste -sd, -
)

need_cert=0
have_san=
if [ ! -s "$cert_dir/server.crt" ] || [ ! -s "$cert_dir/server.key" ]; then
  need_cert=1
else
  # openssl 把 SAN 印成 "DNS:localhost, DNS:lubancat, IP Address:127.0.0.1, …"，
  # 整理成和 want_san 一样的写法再比（地址的写法统一成 IP:）
  have_san=$(openssl x509 -in "$cert_dir/server.crt" -noout -ext subjectAltName 2>/dev/null \
    | tail -n +2 | tr -d ' ' | tr ',' '\n' | sed 's/^IPAddress:/IP:/' | grep . | sort -u | paste -sd, -)
  end=$(openssl x509 -in "$cert_dir/server.crt" -noout -enddate | cut -d= -f2)
  end_s=$(date -d "$end" +%s 2>/dev/null || echo 0)
  if [ "$end_s" -le "$(date -d "+$renew_ahead_days days" +%s)" ]; then
    need_cert=1
    echo "   服务器证书快到期了（$end），重新签一张"
  elif [ "$have_san" != "$want_san" ]; then
    need_cert=1
    echo '   板子的名字或地址变了，重新签服务器证书'
  fi
fi
if [ "$need_cert" = 1 ]; then
  note "签发服务器证书（有效期 $cert_days 天）"
  tmp=$(mktemp -d)
  printf 'subjectAltName=%s\nbasicConstraints=CA:FALSE\nkeyUsage=digitalSignature,keyEncipherment\nextendedKeyUsage=serverAuth\n' \
    "$want_san" > "$tmp/ext.cnf"
  openssl req -new -newkey rsa:2048 -sha256 -nodes -subj "/CN=$hostname.local" \
    -keyout "$tmp/server.key" -out "$tmp/server.csr" >/dev/null 2>&1
  openssl x509 -req -in "$tmp/server.csr" -CA "$cert_dir/ca.crt" -CAkey "$cert_dir/ca.key" -CAcreateserial \
    -days "$cert_days" -sha256 -extfile "$tmp/ext.cnf" -out "$tmp/server.crt" >/dev/null 2>&1
  install -m 644 "$tmp/server.crt" "$cert_dir/server.crt"
  # 私钥：服务账号要能读
  install -o root -g "$share_group" -m 640 "$tmp/server.key" "$cert_dir/server.key"
  rm -rf "$tmp"
  restart=1
fi

# ---- 4. 配置 ----
# 板上只存密码的哈希，由程序自己算
want_conf=$(mktemp)
trap 'rm -f "$want_conf"' EXIT
# 密码没变就沿用配置里原来的哈希：哈希带随机盐，每次重算都不一样，
# 沿用旧的，配置文件就不用重写，服务也不用重启
password_hash=
if [ -n "$WEB_PASSWORD" ]; then
  if [ -r "$conf_dir/config.json" ]; then
    old_hash=$(sed -n 's/.*"password_hash": *"\([^"]*\)".*/\1/p' "$conf_dir/config.json")
    if [ -n "$old_hash" ] && printf '%s\n' "$WEB_PASSWORD" | "$bin" verify "$old_hash"; then
      password_hash=$old_hash
    fi
  fi
  [ -n "$password_hash" ] || password_hash=$(printf '%s\n' "$WEB_PASSWORD" | "$bin" hash)
fi
# 不设密码时 password_hash 就是空串
sed -e "s|@@ROOT@@|$share_dir|" -e "s|@@TRASH@@|$trash_dir|" -e "s|@@DATA_DIR@@|$data_dir|" \
    -e "s|@@HTTP_ADDR@@|$http_addr|" -e "s|@@HTTPS_ADDR@@|$https_addr|" \
    -e "s|@@CERT_FILE@@|$cert_dir/server.crt|" -e "s|@@KEY_FILE@@|$cert_dir/server.key|" \
    -e "s|@@CA_FILE@@|$cert_dir/ca.crt|" \
    -e "s|@@USERNAME@@|$WEB_USER|" -e "s|@@PASSWORD_HASH@@|$password_hash|" \
    "$here/files/nasweb-config.json" > "$want_conf"
if ! cmp -s "$want_conf" "$conf_dir/config.json"; then
  note "写入 $conf_dir/config.json"
  install -o root -g "$share_group" -m 640 "$want_conf" "$conf_dir/config.json"
  restart=1
fi

# ---- 5. 服务 ----
unit=/etc/systemd/system/$app.service
if ! cmp -s "$here/files/nasweb.service" "$unit"; then
  note "安装 systemd 单元 $unit"
  install -m 644 "$here/files/nasweb.service" "$unit"
  systemctl daemon-reload
  restart=1
fi
if ! systemctl is-enabled --quiet "$app" 2>/dev/null; then
  note "设置 $app 开机自启"
  systemctl enable "$app" >/dev/null 2>&1
fi
if ! systemctl is-active --quiet "$app" 2>/dev/null; then
  note "启动 $app"
  systemctl start "$app"
elif [ "$restart" = 1 ]; then
  note "重启 $app"
  systemctl restart "$app"
fi

# ---- 6. 自检 ----
https_port=${https_addr##*:}
http_port=${http_addr##*:}
body=
for _ in 1 2 3 4 5 6 7 8 9 10; do
  body=$(curl -sk --max-time 3 "https://localhost:$https_port/api/health" 2>/dev/null || true)
  [ "$body" = '{"ok":true}' ] && break
  sleep 1
done
[ "$body" = '{"ok":true}' ] || die "自检失败：$app 没有在 https://localhost:$https_port 上应答（用 journalctl -u $app 看原因）。"
code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "http://localhost:$http_port/" 2>/dev/null || true)
[ "$code" = 200 ] || die "自检失败：HTTP :$http_port 返回了 $code（journalctl -u $app 看原因）。"
openssl verify -CAfile "$cert_dir/ca.crt" "$cert_dir/server.crt" >/dev/null 2>&1 || die '自检失败：服务器证书通不过 CA 的验证。'
# 服务账号要能往根目录和回收站里写（硬盘上靠的是挂载参数）
for d in "$share_dir" "$trash_dir"; do
  sudo -u "$run_user" sh -c 'f=$1/.nasweb-write-test; echo test > "$f" && rm -f "$f"' _ "$d" \
    || die "自检失败：$run_user 往 $d 写不进东西（看它的属主、属组和权限）。"
done

if [ "$changed" = 0 ]; then
  echo '已是目标状态，无需改动。'
else
  echo "完成：$app 已就绪（HTTP $http_addr，HTTPS $https_addr）。"
  echo "手机上要安装的 CA 证书：$cert_dir/ca.crt（应用里的“安装与证书”页面可以下载）。"
fi
echo "根目录：$share_dir（回收站 $trash_dir）；登录：$([ -n "$WEB_PASSWORD" ] && echo '需要密码' || echo '不设密码')"
echo "服务器证书里的名字和地址：$want_san"
