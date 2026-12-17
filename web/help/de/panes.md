# Die Bereiche neben dem Editor

Neben dem Editor steht ein Dock mit Bereichen, jeder hinter einem Tab:

- `Preview` zeigt die [Markdown-Vorschau](preview.md).
- `Copyedit` zeigt das [Lektorat-Werkzeug](copyedit.md).
- `Comments` listet die Kommentare der Seite (siehe unten).
- `Render` [rendert das Projekt](render.md).
- `Git` zeigt [die Änderungen seit dem letzten Commit](git.md).
- `Images` listet die Bilder des Projekts (siehe unten).
- `Bookmarks` listet die Seiten mit Lesezeichen (siehe unten). Er kommt mit dem ersten Lesezeichen ins Dock.
- `Lint` listet, was der Linter im Projekt findet (siehe unten). Er kommt mit dem ersten Befund ins Dock.
- `Publish` kopiert die gerenderte Ausgabe zu den Zielen, die `folio.yml` unter `publish:` nennt (siehe unten).
- `Scratchpad` nimmt Text auf, den du hineinkopierst, je Einfügen einen bearbeitbaren Eintrag, jeder mit einem 🗑️ zum Entfernen. Klicke in den Bereich und füge ein. Die Einträge bleiben im Browser-Tab, auch über einen Wechsel zu *Config* und zurück, und verschwinden, wenn der Tab geschlossen wird.
- `Help` zeigt diese Hilfe.

## Tabs und Gruppen

Die Bereiche sind in Gruppen zusammengefasst. Eine Gruppe zeigt jeweils einen Bereich: Klicke auf einen Tab, um seinen Bereich nach vorn zu holen.

Ziehe einen Tab, um die Bereiche neu anzuordnen, so wie Editor-Tabs in VS Code:

- Lass ihn zwischen den Tabs einer Gruppe los, um ihn dorthin zu verschieben, an die Stelle, an der du ihn loslässt. So ordnest du auch die Tabs einer Gruppe um.
- Lass ihn nahe am linken oder rechten Rand einer Gruppe los, um ihn in eine eigene Gruppe neben dieser zu stellen.
- Lass ihn nahe am oberen oder unteren Rand einer Gruppe los, um ihn über oder unter diese Gruppe zu stellen.

Während du ziehst, ist der Teil der Gruppe schattiert, den der Bereich einnehmen würde. Eine Gruppe, deren letzter Tab weggezogen wird, verschwindet.

## Bereiche schließen und öffnen

Tabs haben keine Schließen-Schaltfläche, ein Klick auf einen Tab schließt seinen Bereich also nie versehentlich. Schließe einen Bereich über das Menü `Panes ▾` oder mit einem Klick der mittleren Maustaste auf seinen Tab. Ist der letzte Bereich geschlossen, nimmt der Editor die ganze Breite ein.

Das Menü `Panes ▾` in der oberen Leiste listet alle Bereiche, die offenen mit einem Häkchen. Wähle einen geschlossenen, um ihn zu öffnen, einen offenen, um ihn zu schließen. `Reset layout` stellt alle Bereiche wieder in eine Gruppe.

## Der Kommentarbereich

Der Kommentarbereich listet die [Kommentare](editor.md) der Seite im Editor, in ihrer Reihenfolge, jeden mit Verfasser und Datum, seinem Text, der kommentierten Stelle und seinen Antworten. Er folgt dem Editor beim Tippen.

- Ein Klick auf einen Kommentar setzt den Cursor im Editor an seinen Text.
- `Reply` schreibt eine signierte und datierte Antwort in den Editor, wo du sie tippst.
- `Remove` entfernt nach Rückfrage den Kommentar und seine Antworten; der kommentierte Text bleibt.

Unter den Kommentaren listet der Bereich die TODOs, die in HTML-Kommentaren stehen, etwa `<!-- ==TODO== Einrichtung erklären, siehe [die Doku](https://example.com). -->`. Jedes zeigt den Text des Kommentars als Markdown, sodass seine Links anklickbar sind; sie öffnen sich in einem neuen Browser-Tab. Ein Klick auf ein TODO, nur nicht auf einen Link, setzt den Cursor im Editor an seine Stelle.

Solange die Seite einen Kommentar oder ein TODO in einem Kommentar enthält, trägt der Tab `Comments` einen roten Punkt, auch wenn ein anderer Bereich vorn liegt.

## Der Bildbereich

Der Bildbereich listet die Bilder im Bildordner des Projekts (`assets/images`, sofern `assets` in der `folio.yml` keinen anderen nennt) und seinen Unterordnern. Über der Liste findest du:

- Das Ansichtsmenü: `List` zeigt den Namen jedes Bilds mit einem winzigen Vorschaubild, `Small thumbnails` zeigt ein Raster, und `Large thumbnails` zeigt ein Bild pro Zeile, so breit wie der Bereich.
- Das Sortiermenü: nach Name oder Änderungsdatum, jeweils aufsteigend (↑) oder absteigend (↓).
- Das Suchfeld: Tippe einen Teil eines Dateinamens, und die Liste zeigt nur noch die Bilder, deren Name ihn enthält, ohne auf Groß- und Kleinschreibung zu achten. Leere das Feld, um wieder alle zu sehen.

Ein Klick auf das `+` oben rechts an einem Bild fügt an der Cursorposition im Editor einen Link darauf ein, etwa `![](/assets/images/diagramm.png)`. Der Cursor steht danach zwischen den eckigen Klammern, sodass du gleich die Bildbeschreibung tippen kannst. Steht in der Zeile Text neben dem Cursor, ist das Bild ein Inline-Bild, und der Link bekommt `{height=1.5em}`, damit das Bild so hoch ist wie der Text um es herum; die Höhe kannst du ändern oder entfernen. `Strg-Z` nimmt den Link zurück.

Die Liste folgt dem Ordner: ein Bild, das du hinzufügst, änderst oder löschst, erscheint dort entsprechend. Dateien und Ordner, deren Name mit `.` oder `_` beginnt, fehlen. Hast du folio schon vor diesem Bereich benutzt, öffne ihn über das Menü `Panes ▾`.

## Der Lesezeichenbereich

Der Lesezeichenbereich listet jede Seite, die mit dem Button 🔖 des Editors ein Lesezeichen bekam, mit Titel und Pfad. Ein Klick öffnet sie.

## Der Lint-Bereich

Der Lint-Bereich listet, was `folio lint` im ganzen Projekt findet: nicht geschlossene `:::`-Blöcke, überzählige h1-Überschriften, Querverweise, die ins Leere oder auf mehr als ein Ziel zeigen, und Abbildungen, auf die nicht verwiesen werden kann, weil eine Überschrift oder Abbildung ihrer Seite ihren Bezeichner schon trägt. Ein Klick auf einen Befund öffnet seine Seite mit dem Cursor in seiner Zeile.

Das Projekt wird alle 10 Sekunden erneut geprüft, ob der Bereich vorn liegt oder nicht; `lint: interval:` in den [Einstellungen](settings.md) setzt eine andere Zahl von Sekunden, und `0` prüft nur, wenn der Bereich sichtbar wird. Solange es Befunde gibt, trägt der Tab `Lint` einen roten Punkt.

## Der Hilfebereich

Der Hilfebereich zeigt diese Seiten. Links zwischen Hilfeseiten öffnen sich im Bereich selbst; ein Link zu einer Website öffnet sich in einem neuen Browser-Tab. Über der Seite findest du:

- `◀ Zurück` führt zur zuvor gelesenen Hilfeseite zurück.
- `Inhalt` bringt dich zum Inhaltsverzeichnis.
- Das Dropdown springt zu jedem Hilfethema.
- Das Sprachmenü schaltet die Hilfe zwischen Englisch und Deutsch um. Die Hilfe startet in der Sprache deines Systems, wenn es sie gibt, sonst auf Englisch; sobald du eine wählst, bleibt deine Wahl erhalten.

Der Bereich merkt sich die Seite, die du gelesen hast, auch über Sitzungen hinweg. Er ist auch da, wenn keine Seite geöffnet ist, so kannst du die Hilfe lesen, bevor du ein Projekt öffnest oder eine Seite auswählst.

## Größe ändern

- Der Teiler zwischen Editor und Dock ändert die Breite beider.
- Die Linie zwischen zwei Gruppen verschiebt Platz von einer zur anderen.

Auch der Baum ganz links hat einen eigenen Teiler.

## Gemerkt

Welche Bereiche offen sind, wie sie gruppiert und angeordnet sind, welcher Tab vorn liegt und die Größen werden über Seitenwechsel, Neuladen und Sitzungen hinweg gemerkt.

Zurück zum [Inhalt](index.md).

## Der Publish-Bereich

Der Publish-Bereich listet die Ziele aus der `folio.yml` des Projekts, unter `publish:`, jedes mit seinem Namen und wohin es geht:

```yaml
publish:
  MySite:
    type: ssh
    host: me@example.com
    path: /var/www/docs
    formats:
      - web
  Share:
    type: folder
    path: /mnt/share/docs
    formats:
      - pdf
      - docx
```

Hake die gewünschten an und klicke `Publish`. Kopiert wird, was das letzte [Rendern](render.md) geschrieben hat. Ist für ein angehaktes Ziel noch nichts gerendert, zeigt der Bereich stattdessen die Render-Auswahl, mit den Formaten dieses Ziels angehakt: Wähle Themen, Zielgruppen und Formate und klicke `Render and publish`. `formats` wählt die Formate, die ein Ziel bekommt, oben die Website für den Webserver und die Dokumente für die Freigabe; ohne `formats` gehen alle Formate. Der Ordner jedes Formats behält seinen Namen: `_output/web` landet in `/var/www/docs/web`. Ein Ziel vom Typ `ssh` wird mit dem `ssh` deines Systems erreicht, eingerichtet wie für ein Terminal. Fragt ssh nach einem Passwort, der Passphrase eines Schlüssels oder ob einem neuen Host zu trauen ist, steht die Frage im Bereich: tippe die Antwort und klicke `Send`, oder `Cancel`, um dieses Ziel auszulassen. `folio publish MySite` tut dasselbe im Terminal.
