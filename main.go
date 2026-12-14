package main

import (
	"fmt"
	"log"
)

func main() {
	db, err := Open("/home/david/projects/bitcask/tests")
	if err != nil {
		log.Fatal(err)
	}

	defer db.Close()

	db.Put("name", "David")
	db.Put("age", "24")
	db.Put("name", "Júlia")

	v, err := db.Get("name")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(v)
}
