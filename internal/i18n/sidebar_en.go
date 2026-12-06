package i18n

func init() {
	for german, translated := range map[string]string{
		"Aktuelle Wiedergabe":                         "Current Playback",
		"Hier legst du fest, was als Nächstes läuft.": "Choose what plays next.",
		"Dateien hierher ziehen oder hinzufügen.":     "Drop files here or choose Add.",
		"Mehr":                                       "More",
		"Nach oben verschieben":                      "Move up",
		"Nach unten verschieben":                     "Move down",
		"Musiksammlung":                              "Music Collection",
		"Deine Musikordner durchsuchen.":             "Browse your music folders.",
		"Optionen":                                   "Options",
		"Quellen verwalten":                          "Manage music folders",
		"Gefundene Titel zur Warteschlange":          "Add all matches to queue",
		"Keine passenden Titel.":                     "No matching tracks.",
		"Keine Titel in der Bibliothek.":             "No tracks in your library.",
		"Gespeicherte Listen":                        "Saved Lists",
		"Titellisten für später aufheben.":           "Keep track lists for later.",
		"Queue speichern":                            "Save queue",
		"Speichere eine Warteschlange als Playlist.": "Save a queue as a playlist.",
		"Wähle eine Playlist für ihre Titel.":        "Select a playlist to see its tracks.",
		"Bearbeiten":                                 "Edit",
		"Mit Warteschlange aktualisieren":            "Update from queue",
	} {
		english[german] = translated
	}
}
