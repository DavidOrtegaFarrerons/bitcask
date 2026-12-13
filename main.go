package main

import "log"

func main() {
	db, err := Open("/home/david/projects/bitcask/tests")
	if err != nil {
		log.Fatal(err)
	}

	defer db.Close()

	db.Put("name", "David")
}
