package i18n

func init() {
	for german, translated := range map[string]string{
		"Zu Playlist hinzufügen":                                   "Add to playlist",
		"Neue Playlist …":                                          "New playlist…",
		"Zu „%s“ hinzugefügt.":                                     "Added to “%s”.",
		"Bereits in „%s“ enthalten.":                               "Already in “%s”.",
		"Erstelle eine Playlist oder speichere die Warteschlange.": "Create a playlist or save the queue.",
		"Noch keine Titel. Wähle „Bearbeiten“.":                    "No tracks yet. Choose Edit.",
		"Erstellen":          "Create",
		"Titel bearbeiten …": "Edit tracks…",
		"Füge Dateien oder Titel aus deiner Bibliothek hinzu.":     "Add files or tracks from your library.",
		"Du kannst Dateien auch hierher ziehen.":                   "You can also drop files here.",
		"Datei hinzufügen":                                         "Add file",
		"Aus Bibliothek …":                                         "From library…",
		"Nur diese Playlist ändert sich, nicht die Warteschlange.": "Changes only this playlist, not the queue.",
		"Titel bearbeiten: %s":                                     "Edit tracks: %s",
		"Playlist-Änderungen verwerfen?":                           "Discard playlist changes?",
		"Die gespeicherte Playlist bleibt unverändert.":            "Your saved playlist will stay unchanged.",
		"Verwerfen":                          "Discard",
		"Weiter bearbeiten":                  "Keep editing",
		"Audiodatei zur Playlist hinzufügen": "Add an audio file to the playlist",
		"Zur Playlist hinzufügen":            "Add to playlist",
		"Zur Playlist hinzugefügt.":          "Added to playlist.",
		"Titel aus der Bibliothek":           "Tracks from the library",
	} {
		english[german] = translated
	}
}
