package main

type config struct {
	botName       string
	prefix        string
	allowNoPrefix bool
	pairingPhone  string
	pairingName   string
	sessionDB     string
	logLevel      string
}

func loadConfig() config {
	// Ubah langsung di sini kalau mau ganti setting.
	return config{
		botName:       "Nocturne",
		prefix:        ".",
		allowNoPrefix: true, // true = "listmenu" juga jalan, false = wajib ".listmenu"
		pairingPhone:  "6281460325261",   // isi nomor (contoh "628xxxxxxxxxx") untuk pairing, kosongkan untuk QR
		pairingName:   "Chrome (Linux)",
		sessionDB:     "database/whatsmeow.db",
		logLevel:      "debug",
	}
}
