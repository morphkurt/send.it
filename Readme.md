# Sendit - Minimal File Upload Service

## Description
Sendit is a simple HTTP file upload service using S3. Supports upload, download, delete, random URLs, optional expiry, and HTTP header authentication.

## Environment Variables

| Name             | Description                                      |
|------------------|--------------------------------------------------|
| `AWS_ACCESS_KEY` | Garage S3 access key                             |
| `AWS_SECRET_KEY` | Garage S3 secret key                             |
| `BUCKET`         | S3 bucket name                                   |
| `S3_ENDPOINT`    | Garage endpoint URL                              |
| `BASE_URL`       | Public base URL returned for uploaded files      |
| `EXPIRE_DAYS`    | Optional file expiry in days                     |
| `UPLOAD_KEY`     | Value for `X-Auth-Token` header for auth         |

## Build Docker Image
```bash
docker build --platform linux/amd64 -t sendit:latest .
```

## Run Locally
```bash
docker run -p 8080:8080 \
  -e AWS_ACCESS_KEY=RS2025USER \
  -e AWS_SECRET_KEY=YOURSECRET \
  -e BUCKET=transfersh \
  -e S3_ENDPOINT=http://host.docker.internal:3900 \
  -e BASE_URL=http://localhost:8080 \
  -e EXPIRE_DAYS=1 \
  -e UPLOAD_KEY=supersecretkey \
  sendit:latest
```

## Usage Examples

### Upload File (random URL if no filename)
```bash
curl -v -H "X-Auth-Token: supersecretkey" \
     --upload-file INSTALL.md http://localhost:8080/
```

**Response:**
```
http://localhost:8080/<file-key>
```

### Upload File (custom filename)
```bash
curl -v -H "X-Auth-Token: supersecretkey" \
     --upload-file INSTALL.md http://localhost:8080/INSTALL.md
```

### Download File
```bash
curl -v -H "X-Auth-Token: supersecretkey" \
     http://localhost:8080/<file-key> -o INSTALL.md
```

### Delete File
```bash
curl -v -X DELETE -H "X-Auth-Token: supersecretkey" \
     http://localhost:8080/<file-key>
```

## Docker Compose Example
```yaml
services:
  sendit:
    image: senditnow/sendit:latest
    ports:
      - "8080:8080"
    environment:
      AWS_ACCESS_KEY: RS2025USER
      AWS_SECRET_KEY: YOURSECRET
      BUCKET: transfersh
      S3_ENDPOINT: http://garage:3900
      BASE_URL: http://localhost:8080
      EXPIRE_DAYS: 1
      UPLOAD_KEY: supersecretkey
    platform: linux/amd64
```
```