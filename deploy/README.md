# Deploy

The assistant runs on the same server as Gatehouse and Life Hub and is reached only through Tailscale.

## How a version gets there

1. A pull request from `staging` to `main` is merged.
2. The release workflow runs CI, builds the image and, only when everything passed, points the `production` tag to it.
3. The server looks for that tag every minute and runs `deploy.sh`: it saves a copy of the database, starts the new copy next to the old one, waits for it to be healthy and only then stops the old one.

The new copy updates the database when it starts, while the old one is still serving. So a migration must never remove or rename something the previous version uses.

## First install

1. Copy this folder to `/opt/assistant`, create `.env` from `.env.example` and run `chmod 600 .env`.
2. Copy `alerts.env` from `/opt/gatehouse` to receive the alerts.
3. In Gatehouse, create one confidential client for each service, with only the client credentials grant: `life-hub-events` in the realm `life-hub` and `gatehouse-events` in `master`.
4. The containers talk to each other through the host. Let the network of the assistant reach Gatehouse, and the networks of Life Hub and Gatehouse reach the assistant:

   ```sh
   ufw allow from 172.30.92.0/24 to any port 443 proto tcp
   ufw allow from 172.30.91.0/24 to any port 8445 proto tcp
   ufw allow from "$(docker network inspect -f '{{(index .IPAM.Config 0).Subnet}}' gatehouse-production_default)" to any port 8445 proto tcp
   ```

5. Add the site from `Caddyfile.example` to the Caddyfile and reload Caddy.
6. Copy `systemd/` to `/etc/systemd/system`, replace `DEPLOY_USER` with the user that runs Docker and enable `assistant-deploy.timer`, `assistant-watch.timer` and `assistant-backup.timer`.
7. Set the address and the secret of each client in the `.env` of Life Hub and of Gatehouse, and start them again.

## Conversation

The core asks the services to do things with its own client. Without these settings it only talks about itself.

1. In the realm `life-hub`, create the confidential client `assistant-core`, with only the client credentials grant, and the public client `assistant-app` for the app.
2. Let the network of the assistant reach Life Hub:

   ```sh
   ufw allow from 172.30.92.0/24 to any port 8444 proto tcp
   ```

3. Fill `ASSISTANT_SERVICE_ADDRESSES`, `ASSISTANT_CLIENT_ISSUER` and `ASSISTANT_CLIENT_SECRET` in `.env`.
4. Copy the speech file to the server, let the container read it and set `ASSISTANT_SPEECH` to its path. `assistant speech <file>` checks it.

Update the assistant before Life Hub: an older core refuses a registration with skills.

## Notices

The core looks at the measurements every minute and sends what is out of place to the ntfy topic in `alerts.env`, the same one of the other alerts. The rules are in `core/internal/notices/rules.go`. Without the topic, the notices stay only in the conversation.

## Voice

`listener` (whisper.cpp) turns speech into text and `speaker` (Piper) turns text into speech. Both are in a network without a way out and have no open port. They need about 600 MB of memory.

```sh
./fetch-voice.sh
```

It downloads 250 MB to `voice/` and checks every file. The next deploy starts both programs. Without them the conversation goes on by text. The recordings only pass through memory and are never kept.

## App updates

- **Code of the app.** The release workflow bundles it into the core image, without any address. When the phone asks, the core adds `ASSISTANT_PUBLIC_URL` and the issuer of the `assistant-app` owner, signs the answer with `app/update-key.pem` and the app downloads it. Install the key once, readable by the user with id 1000:

  ```sh
  mkdir -p /opt/assistant/app/releases
  install -m 600 update-key.pem /opt/assistant/app/update-key.pem
  ```

- **Native part.** `app/scripts/publish-apk.sh` puts a signed APK in `app/releases` and the app offers to install it.

## Backup

`backup.sh` runs as root every hour and keeps one encrypted copy per day in `/var/backups/assistant`, the last 30. When `ASSISTANT_BACKUP_TO` is set it also sends each copy to that computer through Taildrop, waiting for it to be on.

```sh
age -d -i private-key.txt assistant-2026-12-28.dump.age > assistant.dump
docker compose exec -T postgres pg_restore -U assistant -d assistant --clean --if-exists < assistant.dump
```
