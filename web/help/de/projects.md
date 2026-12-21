# Projekte öffnen

Ein Projekt ist ein Dokumentbaum aus Markdown-Seiten, optional mit einer `folio.yml`. `folio web` zeigt jeweils ein Projekt.

## folio web starten

```sh
folio web                    # serve the project given by --project (default: the current directory)
folio web ../handbook        # serve that project instead
folio web --addr localhost:9000  # listen elsewhere
folio web --browser          # and open the app in your browser
```

- Ein Pfad nach `web` benennt das zu öffnende Projekt. Er hat Vorrang vor `--project`.
- Ohne Pfad ist das Projekt das, das `--project` (oder `-p`) angibt, sonst das aktuelle Verzeichnis.
- Der Befehl läuft, bis du ihn unterbrichst, und gibt den Link aus, den du öffnest. Der Link meldet deinen Browser bei diesem Lauf an; ohne ihn antwortet `folio web` nicht. Öffne nach einem Neustart den neuen Link; noch offene Tabs funktionieren dann wieder.
- `--browser` öffnet diese Adresse in deinem Standardbrowser. Der Eintrag im Windows-Startmenü startet `folio web --browser` mit minimiertem Konsolenfenster; wer das Fenster schließt, beendet `folio web`. Meldet der Browser, er sei nicht angemeldet, etwa nachdem du ihn geschlossen und wieder geöffnet hast, starte Foolscap Folio noch einmal aus dem Startmenü: Es öffnet einen neuen, angemeldeten Tab.
- Ein Ordner ohne `folio.yml`, etwa der, in dem das Startmenü startet, öffnet kein Projekt. Wähle eines mit `Open`.

## Adresse und Port

- Standardmäßig lauscht `folio web` auf `localhost:8199`.
- Ein Projekt kann im Abschnitt `web` seiner `folio.yml` eine eigene Adresse angeben: `port` ist der Port, `baseurl` ist `localhost` oder eine Loopback-Adresse wie `127.0.0.1`. Zum Beispiel:

  ```yaml
  web:
    baseurl: localhost
    port: 8200
  ```

  Gelesen wird sie aus dem Projekt, mit dem `folio web` gestartet wird.
- Ist dieser Port belegt, meist durch ein anderes `folio web`, wird der nächsthöhere probiert und so weiter, bis ein freier gefunden ist. Die tatsächlich verwendete Adresse wird ausgegeben.
- Eine Adresse, die du mit `--addr` angibst, hat Vorrang vor der `folio.yml` und wird genau so verwendet. Ist sie belegt, ist das ein Fehler.
- Nur `--addr` macht `folio web` für andere Rechner erreichbar, zum Beispiel `--addr 192.168.1.5:9000` oder `--addr :9000` für alle Adressen des Rechners. Tu das nur in einem Netz, dem du vertraust: Die Verbindung ist nicht verschlüsselt, und wer den Link hat, kann auf deinem Rechner Dateien ändern und Befehle ausführen.

## Ein Projekt öffnen

Die obere Leiste zeigt den Titel des offenen Projekts, dann `Open`, dann `↻ Reload`.

- Der Titel ist der `title` aus der `folio.yml` des Projekts. Ohne ihn ist es der Ordnername des Projekts. Fahre mit der Maus darüber, um den vollen Pfad zu sehen.
- `Open` zeigt einen Ordnerdialog. Er beginnt in dem Ordner, aus dem du zuletzt ein Projekt geöffnet hast, mit diesem Projekt ausgewählt. Beim ersten Mal beginnt er im aktuellen Verzeichnis.
- Ordner, die Projekte sind (sie enthalten eine `folio.yml`), sind mit 📘 und fett dargestellt.
- Ein Klick wählt einen Ordner aus. Ein Doppelklick oder `Enter` wechselt hinein; bei einem Projekt öffnet es das Projekt. `↑` oder `Backspace` geht einen Ordner nach oben.
- Die Schaltfläche `Open` im Dialog öffnet den ausgewählten Ordner, oder den angezeigten, wenn keiner ausgewählt ist.
- Tippe oder füge einen Pfad in das Feld oben ein und drücke `Enter`, um dorthin zu wechseln.
- Die Liste Recent links enthält die zehn zuletzt geöffneten Projekte, das neueste zuerst. Ein Klick öffnet eines. Ein Projekt, das du über die Kommandozeile gestartet hast, gilt als geöffnet und erscheint beim nächsten Mal in der Liste.
- `Esc` oder `Cancel` schließt den Dialog.
- Ein Ordner ohne `folio.yml` öffnet sich mit einem Angebot im Editorbereich: `Start a new project here` schreibt eine `folio.yml`, eine `_brand.yml` und, in einem leeren Ordner, eine Startseite, wie `folio init`; in einem leeren Ordner schreibt `Create a demo project here` das Demoprojekt, wie `folio init --demo`. Beides öffnet das neue Projekt.
- `↻ Reload` liest die offene Seite und den Baum neu von der Platte.

Beim Öffnen eines Projekts wird alles aktualisiert, was dazugehört: der Seitenbaum, die Bereiche, darunter Render und Git, und die Schaltfläche Editor.

Die Liste der zuletzt geöffneten Projekte steht in der [Einstellungsdatei](settings.md).

## Ein Projekt aus einem Repository öffnen

Du kannst auch mit einem Git-Repository beginnen statt mit einem Ordner auf der Platte.

1. Drücke `Open`, dann `From a repository…`.
2. Füge die Adresse des Repositorys ein, wie die Hosting-Seite sie zeigt: `https://github.com/owner/book.git` oder `git@github.com:owner/book.git`.
3. Liegt das Buch nicht auf dem Standard-Branch, trage seinen `Branch` ein. Liegt es nicht oben im Repository, etwa neben Code, trage unter `Folder of the book in the repository` seinen Ordner ein, zum Beispiel `docs`.
4. Drücke `Clone and open`.

Der Klon landet in folios eigenem Datenordner, du musst also keinen auswählen; unter `Where the clone goes` kannst du einen anderen angeben. Dort entsteht ein neuer Ordner, der nach dem Repository benannt ist. Wird dasselbe Repository noch einmal geklont, öffnet folio den vorhandenen Klon.

Hat der Ordner des Buchs eine `folio.yml`, wird er sofort geöffnet. Sonst zeigt der Dialog ihn, damit du den Unterordner mit dem Buch auswählen kannst.

Erreicht git den Host nicht, der Browser aber schon, verlangt das Netz meist einen Proxy, von dem git nichts weiß. Unter Windows klont folio dann noch einmal über den Proxy, den Windows verwendet, und der Klon behält ihn für Pull und Push. Klappt auch das nicht, oder auf anderen Systemen, sagt das Formular, was zu prüfen ist, und nennt den Befehl, der git einen Proxy mitteilt.

Für ein privates Repository bei einem anderen Anbieter, etwa Azure DevOps oder GitLab, füge ein persönliches Zugriffstoken unter `Access token` ein. folio schickt es nur an diesen Host und behält es für Push und Sync.

Danach ist es ein gewöhnliches Projekt in einem eigenen Ordner: Committen, Pushen und Synchronisieren gehen im [Git-Bereich](git.md) oder im Terminal.

### Bei GitHub anmelden

Ein öffentliches Repository lässt sich ohne Anmeldung klonen. Für ein privates und zum Zurückpushen muss git wissen, wer du bist. Hast du keine Git-Zugangsdaten eingerichtet, drücke im Formular `Sign in to GitHub`:

1. folio zeigt einen kurzen Code und einen Link zu `github.com/login/device`.
2. Öffne den Link, gib den Code ein und erlaube folio den Zugriff.
3. Das Formular zeigt, als wer du angemeldet bist.

folio merkt sich die Anmeldung für den nächsten Start, in einer Datei neben der [Einstellungsdatei](settings.md), die nur du lesen kannst, und schickt sie nur an github.com. `Sign out` vergisst sie. Um folio den Zugriff auch bei GitHub zu entziehen, widerrufe ihn auf github.com unter Settings → Applications.

## folio aktualisieren

`folio web` sucht einmal am Tag nach einer neuen Version. Findet es eine, erscheint rechts in der oberen Leiste ein Button `Update`. Er aktualisiert folio, startet `folio web` mit derselben Adresse und demselben Projekt neu und lädt die Seite neu. `What's new` zeigt danach die Versionshinweise.

Zurück zum [Inhalt](index.md).
