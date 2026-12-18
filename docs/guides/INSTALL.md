# Installing OpenNetManager (Docker Compose)

This guide installs the M1 server with the Docker Compose reference deployment in [`deploy/compose`](../../deploy/compose/README.md): `onm-server` and PostgreSQL 16 on one host. Backups are in [BACKUP_RESTORE.md](../runbooks/BACKUP_RESTORE.md); the master key in [MASTER_KEY.md](../runbooks/MASTER_KEY.md). A summary in Vietnamese is at the end.

M1 has no released images yet: you build the image from this repository.

## Requirements

- Linux on amd64 or arm64.
- For the v1 target size (tier S: up to 300 network devices, 3,000 endpoints): 4 vCPU, 8 GB RAM, 100 GB SSD (PRODUCT_REQUIREMENTS §3).
- Docker Engine with the Compose v2 plugin and Buildx; `git`, `make`, `openssl`, and `sudo` (or a root shell).
- Network: browsers reach the host on TCP 8443 (HTTPS) and 8080 (redirect to HTTPS); building the image needs access to the container registries and to the Go and npm package registries.

## Install

1. Get the source and build the image `onm-server:dev`:

   ```sh
   git clone https://github.com/anhtn1980/opennetmanager.git
   cd opennetmanager
   make image
   ```

2. Optional settings: copy `deploy/compose/.env.example` to `deploy/compose/.env` and add the host name or address browsers use to `ONM_TLS_HOSTS`, so that the generated certificate covers it. Keep the ports at 8443 and 8080.

3. Generate the secrets, once. The script refuses to overwrite existing ones:

   ```sh
   sudo deploy/compose/bootstrap-secrets.sh
   ```

   It writes eight files to `deploy/compose/secrets/`, including `master_key`, the key that encrypts stored credentials. **Back the master key up now**, to a place apart from your database backups ([BACKUP_RESTORE.md](../runbooks/BACKUP_RESTORE.md), "Back up", step 4). Without it the stored credentials cannot be decrypted.

4. Start the stack:

   ```sh
   docker compose -f deploy/compose/compose.yaml up -d
   ```

   The server waits for PostgreSQL, applies the database migrations and starts. `make compose-check` checks the containers' security settings, ports, `/health` and `/ready`.

## First login

The first start prints two things in the server log:

```sh
docker compose -f deploy/compose/compose.yaml logs onm-server
```

- `tls_certificate_sha256`: the fingerprint of the self-signed certificate the server generated.
- `Setup token: …`: a one-time token for first-run setup, with the time it expires (`Expires:`, in UTC, 24 hours after the start). It is printed only to the console, never stored in clear. A restart before setup is complete prints a new token.

If the token has expired, the setup page refuses it as invalid. Restart the server to get a new one, then read the log again:

```sh
docker compose -f deploy/compose/compose.yaml restart onm-server
docker compose -f deploy/compose/compose.yaml logs onm-server
```

Open `https://<host>:8443/`. The browser warns about the self-signed certificate: open its details and check that the SHA-256 fingerprint matches the log line before you continue. Enter the setup token and create the first administrator (password at least 12 characters). You are logged in as that administrator; setup cannot run again.

## Replacing the self-signed certificate

To use a certificate from your own CA, give the server a PEM certificate (with its chain) and its private key. Keep them outside the repository, for example in `/etc/onm/tls/`, the key readable by the server user only:

```sh
sudo chown 65532:65532 /etc/onm/tls/server.key
sudo chmod 0400 /etc/onm/tls/server.key
sudo chmod 0644 /etc/onm/tls/server.crt
```

Then add a second Compose file, `/etc/onm/compose.tls.yaml`:

```yaml
services:
  onm-server:
    environment:
      ONM_TLS_CERT_FILE: /run/secrets/tls_cert
      ONM_TLS_KEY_FILE: /run/secrets/tls_key
    secrets: [tls_cert, tls_key]
secrets:
  tls_cert:
    file: /etc/onm/tls/server.crt
  tls_key:
    file: /etc/onm/tls/server.key
```

and name both files in every Compose command from now on:

```sh
docker compose -f deploy/compose/compose.yaml -f /etc/onm/compose.tls.yaml up -d
```

The log then shows `operator_certificate` and the new certificate's fingerprint. The server warns in its log when the certificate has expired; renewing is replacing the two files and restarting the server.

## Upgrade

Migrations are **forward only**. A newer server applies its new migrations at start; an older server refuses to start on a database that has a migration it does not know (`database has a migration this binary does not know`), so a plain downgrade is not possible in production (ADR-018). To be able to go back, take a backup first.

1. Back up ([BACKUP_RESTORE.md](../runbooks/BACKUP_RESTORE.md)).
2. Get the new version and rebuild the image: `git pull`, then `make image`.
3. Restart with the new image: `docker compose -f deploy/compose/compose.yaml up -d`.
4. Check `docker compose -f deploy/compose/compose.yaml logs onm-server` and log in.

Going back to the previous version means restoring the backup from step 1 with the previous version's image.

## Uninstall

```sh
docker compose -f deploy/compose/compose.yaml down --volumes --remove-orphans
```

This removes the containers, the database and the generated certificate. The secrets stay in `deploy/compose/secrets/` (owned by the container users): keep the master key if you may restore a backup later, then remove the directory with `sudo rm -r deploy/compose/secrets`. `docker image rm onm-server:dev` removes the image.

## Tóm tắt (tiếng Việt)

- **Yêu cầu:** Linux amd64 hoặc arm64; cỡ S (tối đa 300 thiết bị mạng) cần 4 vCPU, 8 GB RAM, 100 GB SSD; Docker có Compose v2 và Buildx, cùng `git`, `make`, `openssl`, `sudo`.
- **Cài đặt:** `make image`, rồi `sudo deploy/compose/bootstrap-secrets.sh` (chạy một lần), rồi `docker compose -f deploy/compose/compose.yaml up -d`. Sao lưu ngay tệp `deploy/compose/secrets/master_key` sang nơi khác, tách khỏi bản sao lưu cơ sở dữ liệu: mất khóa này thì không giải mã được thông tin đăng nhập thiết bị đã lưu.
- **Đăng nhập lần đầu:** xem `docker compose -f deploy/compose/compose.yaml logs onm-server` để lấy dấu vân tay chứng chỉ (`tls_certificate_sha256`) và mã cài đặt (`Setup token`). Mở `https://<máy chủ>:8443/`, so dấu vân tay chứng chỉ trên trình duyệt với dòng trong log, nhập mã và tạo tài khoản quản trị đầu tiên. Mã hết hạn sau 24 giờ (dòng `Expires:`, giờ UTC); nếu đã hết hạn, chạy `docker compose -f deploy/compose/compose.yaml restart onm-server` rồi xem log lại để lấy mã mới.
- **Thay chứng chỉ tự ký:** đặt chứng chỉ và khóa riêng ngoài kho mã, thêm tệp Compose thứ hai như mục "Replacing the self-signed certificate", và dùng cả hai tệp trong mọi lệnh Compose.
- **Nâng cấp:** sao lưu trước; migration chỉ chạy tiến. Bản cũ hơn sẽ từ chối khởi động trên cơ sở dữ liệu có migration nó không biết, nên muốn quay lại phải khôi phục bản sao lưu.
- **Gỡ cài đặt:** `docker compose -f deploy/compose/compose.yaml down --volumes --remove-orphans` xóa dữ liệu; giữ lại khóa chính nếu sau này có thể cần khôi phục.
