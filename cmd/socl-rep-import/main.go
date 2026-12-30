package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"socl-x/internal/archive"
	"socl-x/internal/reputation"
)

func main() {
	filePath := flag.String("file", "", "path to source .xlsx reputation spreadsheet")
	overwriteManual := flag.Bool("overwrite-manual", false, "overwrite manually edited records")
	exportEnc := flag.String("export-enc", "", "optional path to write encrypted .soclrep.enc seed backup")
	verify := flag.Bool("verify", true, "verify zero plaintext leakage in MongoDB after import")
	flag.Parse()

	if *filePath == "" {
		log.Fatal("-file is required")
	}
	secret := os.Getenv("REPUTATION_MASTER_KEY")
	if secret == "" {
		secret = os.Getenv("APP_SECRET_KEY")
	}
	if len(secret) < 16 {
		log.Fatal("REPUTATION_MASTER_KEY or APP_SECRET_KEY (>=16 chars) is required")
	}
	cipher, err := reputation.NewCipher(secret)
	if err != nil {
		log.Fatalf("cipher init: %v", err)
	}

	var raw []byte
	if *filePath == "-" {
		raw, err = io.ReadAll(io.LimitReader(os.Stdin, 32<<20))
	} else {
		raw, err = os.ReadFile(*filePath)
	}
	if err != nil {
		log.Fatalf("read file: %v", err)
	}
	entries, warnings, err := reputation.ParseExcelBytes(raw)
	if err != nil {
		log.Fatalf("parse excel: %v", err)
	}
	log.Printf("parsed %d entries (%d warnings) in memory", len(entries), len(warnings))

	mongoURI := os.Getenv("MONGO_URI")
	dbName := os.Getenv("MONGO_DB")
	if dbName == "" {
		dbName = "soclx_archive"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var st reputation.Store = reputation.NewMemoryStore()
	if mongoURI != "" {
		arch, err := archive.OpenMongo(ctx, mongoURI, dbName)
		if err != nil {
			log.Fatalf("connect mongo: %v", err)
		}
		defer func() { _ = arch.Close(context.Background()) }()
		mst, err := reputation.NewMongoStore(ctx, arch.DB())
		if err != nil {
			log.Fatalf("init mongo reputation store: %v", err)
		}
		st = mst
	} else if *exportEnc == "" {
		log.Fatal("MONGO_URI is required unless -export-enc is specified")
	}

	svc := reputation.NewService(st, cipher)
	_ = svc.Reload(ctx)
	res, err := svc.ImportEntriesDirect(ctx, entries, *overwriteManual, reputation.Actor{ID: "cli", Name: "socl-rep-import"})
	if err != nil {
		log.Fatalf("import failed: %v", err)
	}
	log.Printf("import complete: added=%d updated=%d skipped=%d unchanged=%d", res.Added, res.Updated, res.Skipped, res.Unchanged)

	if *verify && mongoURI != "" {
		docs, err := st.ListAllEncryptedEntries(ctx)
		if err != nil {
			log.Fatalf("verify list: %v", err)
		}
		for _, doc := range docs {
			b, _ := json.Marshal(doc)
			s := string(b)
			if strings.Contains(s, "陆万俭") || strings.Contains(s, "人工智能的哲学基础与伦理") || strings.Contains(s, "欧阳珊") || strings.Contains(s, "章志华") {
				log.Fatalf("SECURITY FAILURE: plaintext detected in MongoDB doc %s", doc.EntryID)
			}
		}
		fmt.Printf("VERIFIED: %d encrypted reputation documents stored with zero plaintext leakage\n", len(docs))
	}

	if *exportEnc != "" {
		enc, err := svc.AdminExportBackup(ctx, reputation.Actor{ID: "cli", Name: "socl-rep-import"})
		if err != nil {
			log.Fatalf("export encrypted backup: %v", err)
		}
		if err := os.WriteFile(*exportEnc, enc, 0o600); err != nil {
			log.Fatalf("write backup file: %v", err)
		}
		fmt.Printf("EXPORTED_ENC: %s (%d bytes)\n", *exportEnc, len(enc))
	}
}
