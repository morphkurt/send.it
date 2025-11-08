package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/skip2/go-qrcode"
)

var (
	s3Client    *s3.Client
	bucket      string
	baseURL     string
	expireAfter time.Duration
	authHeader  string
	authToken   string
)

// generate random hex ID
func randID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func checkAuth(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get(authHeader) != authToken {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprintf(w, "unauthorized\n")
		return false
	}
	return true
}

func uploadHandler(w http.ResponseWriter, r *http.Request) {
	if !checkAuth(w, r) {
		return
	}
	fileName := strings.TrimPrefix(r.URL.Path, "/")
	if fileName == "" {
		fileName = randID()
	}

	ctx := context.Background()
	uploader := manager.NewUploader(s3Client)
	_, err := uploader.Upload(ctx, &s3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(fileName),
		Body:   r.Body, // streaming works
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	url := fmt.Sprintf("%s/%s", baseURL, fileName)
	fmt.Fprintln(w, url)
	log.Printf("Uploaded %s", fileName)
}

func deleteHandler(w http.ResponseWriter, r *http.Request) {
	if !checkAuth(w, r) {
		return
	}
	key := strings.TrimPrefix(r.URL.Path, "/")
	if key == "" {
		http.Error(w, "missing key", http.StatusBadRequest)
		return
	}

	ctx := context.Background()
	_, err := s3Client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	fmt.Fprintf(w, "Deleted %s\n", key)
}
func downloadHandler(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/")
	if key == "" {
		http.Error(w, "missing file key", http.StatusBadRequest)
		return
	}

	// Build the public URL
	url := fmt.Sprintf("%s/%s", baseURL, key)

	// Check if ?qr query param exists
	if _, ok := r.URL.Query()["qr"]; ok {
		// Generate QR code
		png, err := qrcode.Encode(url, qrcode.Medium, 256)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
		return
	}

	// Otherwise, serve the file normally from Garage/S3
	obj, err := s3Client.GetObject(context.Background(), &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	defer obj.Body.Close()

	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%s", key))
	io.Copy(w, obj.Body)
}

func cleanupOldFiles() {
	for {
		log.Println("Running cleanup...")
		ctx := context.Background()

		list, err := s3Client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket: aws.String(bucket),
		})
		if err != nil {
			log.Printf("List error: %v", err)
			time.Sleep(time.Hour)
			continue
		}

		cutoff := time.Now().Add(-expireAfter)
		for _, obj := range list.Contents {
			if obj.LastModified != nil && obj.LastModified.Before(cutoff) {
				_, err := s3Client.DeleteObject(ctx, &s3.DeleteObjectInput{
					Bucket: aws.String(bucket),
					Key:    obj.Key,
				})
				if err != nil {
					log.Printf("Delete failed for %s: %v", *obj.Key, err)
					continue
				}
				log.Printf("Deleted expired file: %s", *obj.Key)
			}
		}

		time.Sleep(6 * time.Hour)
	}
}

func main() {
	endpoint := os.Getenv("S3_ENDPOINT")
	accessKey := os.Getenv("AWS_ACCESS_KEY")
	secretKey := os.Getenv("AWS_SECRET_KEY")
	region := os.Getenv("S3_REGION")
	bucket = os.Getenv("BUCKET")
	listen := os.Getenv("LISTEN_ADDR")
	authHeader = os.Getenv("AUTH_HEADER")
	authToken = os.Getenv("AUTH_TOKEN")

	if listen == "" {
		listen = ":8080"
	}
	baseURL = os.Getenv("BASE_URL")
	if baseURL == "" {
		baseURL = fmt.Sprintf("http://localhost%s", listen)
	}

	expireDays := 7
	if v := os.Getenv("EXPIRE_DAYS"); v != "" {
		fmt.Sscanf(v, "%d", &expireDays)
	}
	expireAfter = time.Duration(expireDays) * 24 * time.Hour

	customResolver := aws.EndpointResolverFunc(func(service, region string) (aws.Endpoint, error) {
		return aws.Endpoint{
			URL:               endpoint,
			HostnameImmutable: true,
		}, nil
	})

	cfg, err := config.LoadDefaultConfig(context.TODO(),
		config.WithRegion(region),
		config.WithEndpointResolver(customResolver),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKey, secretKey, "")),
	)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	s3Client = s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.UsePathStyle = true
	})

	go cleanupOldFiles()

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "PUT":
			uploadHandler(w, r)
		case "GET":
			downloadHandler(w, r)
		case "DELETE":
			deleteHandler(w, r)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})

	log.Printf("Listening on %s (expire after %d days)", listen, expireDays)
	log.Fatal(http.ListenAndServe(listen, nil))
}
