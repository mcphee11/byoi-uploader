package cmd

import (
	"fmt"
	"go.etcd.io/bbolt"
	"time"
)

var bucketName = []byte("ProcessedFiles")

func InitDB(dbPath string) (*bbolt.DB, error) {
	db, err := bbolt.Open(dbPath, 0600, &bbolt.Options{Timeout: 1 * time.Second})
	if err != nil {
		return nil, fmt.Errorf("could not open state db: %w", err)
	}
	err = db.Update(func(tx *bbolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists(bucketName)
		return err
	})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("could not create bucket: %w", err)
	}
	return db, nil
}

func IsFileProcessed(db *bbolt.DB, fileName string) bool {
	var exists bool
	_ = db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketName)
		v := b.Get([]byte(fileName))
		if v != nil {
			exists = true
		}
		return nil
	})
	return exists
}

func MarkFileProcessed(db *bbolt.DB, fileName, conversationID string) error {
	return db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketName)
		val := fmt.Sprintf("COMPLETED|%s|%s", conversationID, time.Now().Format(time.RFC3339))
		return b.Put([]byte(fileName), []byte(val))
	})
}

func PrintDatabaseContents(db *bbolt.DB) error {
	return db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketName)
		if b == nil {
			fmt.Println("(No data found - bucket does not exist)")
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			fmt.Printf("Key: %-15s | Value: %s\n", string(k), string(v))
			return nil
		})
	})
}

func DeleteDatabaseContents(db *bbolt.DB) error {
	return db.Update(func(tx *bbolt.Tx) error {
		if tx.Bucket(bucketName) == nil {
			return nil
		}
		return tx.DeleteBucket(bucketName)
	})
}
