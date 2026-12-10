# Referenz: config.cue

`config.cue` ist folios eigene Einstellungsdatei. Anders als `folio.yml` gehört sie dir und nicht einem Projekt: Sie enthält, was sich `folio web` zwischen den Läufen merkt, dein Lektorat-Setup und Texte, die jedes Projekt verwendet, das du renderst.

## Die Datei

- **Ort.** `<user config dir>/folio/config.cue`: `~/.config/folio/config.cue` unter Linux, `~/Library/Application Support/folio/config.cue` unter macOS, `%AppData%\folio\config.cue` unter Windows. Ein Ordner `qm` aus der Zeit, bevor folio folio hieß, wird einmalig nach `folio` verschoben.
- **Angelegt beim ersten Start** mit den Standardwerten. Dort gefundene Einstellungsdateien im älteren JSON-Format werden einmalig übernommen und in `*.migrated` umbenannt.
- **Privat.** Sie kann API-Schlüssel enthalten und ist daher nur für dich lesbar.
- **Daneben.** Der Ordner enthält auch `custom-css/`, die Stylesheets, die die Vorschau verwenden kann, und kann eine `_brand.yml` enthalten, die jedes Projekt gestaltet, das keine eigene Brand-Datei hat.
- **Bearbeiten.** Bearbeite sie auf dem Reiter `config.cue` der Config-Seite oder mit einem beliebigen Texteditor. folio schreibt die ganze Datei neu, sobald sich in der Weboberfläche eine Einstellung ändert, daher gehen Kommentare verloren, die du zwischen die Einstellungen schreibst; die Werte, die du schreibst, bleiben erhalten.
- **Fehler.** Besteht die Datei die Prüfung nicht, hält `folio web` an und meldet Datei, Zeile und Spalte, statt die einzige Kopie deiner Einstellungen zu überschreiben. Behebe die Zeile und starte erneut.

## Syntax

Die Datei ist in [CUE](https://cuelang.org) geschrieben, einer Obermenge von JSON. Fürs Bearbeiten zählt Folgendes:

- Felder sind `name: value`. Geschweifte Klammern gruppieren Felder; Kommas zwischen Feldern auf getrennten Zeilen sind optional. `a: b: 1` ist die Kurzform von `a: {b: 1}`.
- Texte stehen in doppelten Anführungszeichen, Listen in eckigen Klammern: `["a", "b"]`.
- Kommentare beginnen mit `//`.
- `#Name: {...}` ist eine Definition, ein Schema: Es sagt, welche Felder ein Wert haben darf und von welcher Art. Definitionen sind *geschlossen*, daher ist ein Feld, das sie nicht nennen, ein Fehler.
- In einer Definition bedeutet `string | *"x"` „ein Text, `"x"`, wenn weggelassen“, und `"a" | "b"` bedeutet einen dieser Werte. `=~"^https://"` bedeutet einen Text, der zu diesem regulären Ausdruck passt, `!=""` einen, der nicht leer ist.

## Aufbau

Die Datei hat drei Teile:

1. **Einen Kopf** aus Kommentaren, die sagen, was die Datei ist.
2. **Das Schema**: `#Config` und die Definitionen, die es verwendet. folio schreibt es bei jedem Speichern, daher passt es immer zu dem folio, das du ausführst. Bearbeite es nicht; deine Änderungen würden überschrieben.
3. **Die Einstellungen**, nach der Zeile `config: #Config & {`. Das ist der Teil zum Bearbeiten. Jedes Lesen prüft ihn gegen das Schema.

Ein in den Einstellungen weggelassenes Feld ist kein Fehler: Es nimmt seinen Standardwert, und eine weggelassene Liste oder Map ist leer.

```cue
config: #Config & {
	recent: ["/home/me/docs/handbook"]
	projects: "/home/me/docs/handbook": {
		topics: ["onboarding"]
		audiences: onboarding: ["std"]
		formats: ["web"]
		page: "onboarding/index.md"
	}
	preview: css: "custom.css"
	editor: command: "code {root} --goto {file}"
	user: name: "Jane Doe"
	update: check: "weekly"
	lint: interval: 30
	callouts: fr: {note: "Remarque", tip: "Astuce"}
	strings: fr: {chapter_prefix: "Chapitre"}
	copyedit: {
		mode: "batched"
		active: "claude"
		connections: [{id: "claude", name: "Claude", kind: "anthropic", baseURL: "https://api.anthropic.com/v1", model: "claude-sonnet-5-5", key: "sk-..."}]
		prompts: [{id: "spelling", title: "Spelling", prompt: "Fix spelling mistakes."}]
		selected: ["spelling"]
	}
}
```

## Einstellungen

### recent

Eine Liste von Projektordnern, der zuletzt geöffnete zuerst: die Projekte, die das Feld Open anbietet.

### projects

Was sich `folio web` je Projekt merkt, mit dem Ordner des Projekts als Schlüssel:

| Feld | Typ | Bedeutung |
| --- | --- | --- |
| `topics` | Liste von Texten | Die im Bereich Render gewählten Themen. |
| `audiences` | Map von Thema auf Liste von Texten | Die je Thema gewählten Zielgruppen. |
| `formats` | Liste von Texten | Die gewählten Formate. |
| `draft` | bool | Ob ein Rendern ein Entwurf ist, wie `folio render --draft` es erzeugt. Bei false weggelassen. |
| `page` | Text | Die zuletzt im Editor geöffnete Seite, relativ zum Projektordner. Standard `""`. |

### preview

| Feld | Standard | Bedeutung |
| --- | --- | --- |
| `css` | `"custom.css"` | Das Stylesheet in `custom-css/` neben dieser Datei, in dem die Vorschau gezeigt wird. |

### editor

| Feld | Standard | Bedeutung |
| --- | --- | --- |
| `command` | `"code {root} --goto {file}"` | Die Kommandozeile, die die Schaltfläche Editor der oberen Leiste ausführt. `{root}` ist der Projektordner, `{file}` die in der App geöffnete Seite. Ein Argument, das `{file}` nennt, mit einer Option direkt davor, entfällt, wenn keine Seite geöffnet ist. Anführungszeichen halten ein Argument mit Leerzeichen zusammen. |
| `image` | die eigene Art des Systems, eine Datei zu öffnen | Die Kommandozeile, die ein Doppelklick auf ein Bild in der Vorschau ausführt. `{file}` ist das Bild, `{root}` der Projektordner. |

### user

| Feld | Standard | Bedeutung |
| --- | --- | --- |
| `name` | `""` | Der Name, mit dem deine Kommentare gezeichnet werden. Leer bedeutet der Name, mit dem du am Rechner angemeldet bist. |

### update

| Feld | Standard | Bedeutung |
| --- | --- | --- |
| `source` | folios GitHub-Releases | Wo folio nach neuen Releases sucht: die URL der Beschreibung des neuesten Releases, wie GitHubs REST-API sie liefert (Gitea und Forgejo liefern dasselbe). Nur `https` wird akzeptiert. |
| `check` | `"daily"` | Wie oft `folio web` nach einem neuen Release sucht: `"hourly"`, `"daily"`, `"weekly"` oder `"never"`. `folio upgrade` sucht bei jedem Aufruf. |

### lint

| Feld | Standard | Bedeutung |
| --- | --- | --- |
| `interval` | `10` | Wie viele Sekunden der [Lint-Bereich](panes.md) zwischen zwei Läufen des Linters über das Projekt wartet. `0` prüft nur, wenn der Bereich sichtbar wird. |

### callouts

Die Titel von Callouts, die keinen eigenen Titel haben, je Sprache und Callout-Typ. Die Sprache ist das `lang` des Projekts in `folio.yml`. Englisch und Deutsch sind vorbelegt.

```cue
callouts: fr: {note: "Remarque", tip: "Astuce", warning: "Avertissement", important: "Important", caution: "Attention"}
```

Jede Sprache darf `note`, `tip`, `warning`, `important` und `caution` setzen. Ein Typ, den eine Sprache weglässt, oder eine Sprache, die fehlt, fällt auf die Hauptsprache zurück (`pt` für `pt-BR`), dann auf die Titel, die folio selbst kennt, und zuletzt auf Englisch.

### strings

Texte, die folio in ein Dokument setzt, je Sprache, mit denselben Rückfallstufen wie bei `callouts`:

| Feld | Englisch | Deutsch | Verwendet, wenn ein Format der `folio.yml` setzt |
| --- | --- | --- | --- |
| `section_prefix` | Part | Teil | `section_prefix: true` |
| `chapter_prefix` | Chapter | Kapitel | `chapter_prefix: true` |
| `figure_prefix` | Figure | Abbildung | `numbered_figures: true` |

### todos

Was ein TODO markiert: Ein Entwurfs-Rendering zeigt jede Markierung als Marker, Editor und Vorschau heben sie in einer eigenen Farbe hervor. Jede Markierung erscheint so, wie sie geschrieben ist, `==TODO==` ohne seine Gleichheitszeichen. Eine Markierung, die mit einem Buchstaben oder einer Ziffer beginnt oder endet, zählt nur als ganzes Wort: `TODO` ist ein TODO, `TODOs` nicht. In einem Rendering und in der Vorschau zählen Markierungen in Code nicht.

```cue
todos: ["==TODO==", "TODO", "TBD", "???"]
```

Mit diesen vier beginnt die Datei. Eine leere Liste markiert nichts.

### copyedit

Das Setup des Bereichs Copyedit.

| Feld | Typ | Standard | Bedeutung |
| --- | --- | --- | --- |
| `prompts` | Liste von Prompts | die mitgelieferten Aufgaben | Die Lektoratsaufgaben, die der Bereich anbietet. |
| `connections` | Liste von Verbindungen | keine | Die Modelle, auf denen diese Aufgaben laufen können. |
| `active` | Text | `""` | Die `id` der Verbindung, an die ein Lauf geht. Leer bedeutet die erste. |
| `mode` | `"batched"` oder `"per-task"` | `"batched"` | Ein Aufruf mit allen gewählten Aufgaben oder ein Aufruf je Aufgabe. |
| `selected` | Liste von Texten | keine | Die IDs der im Bereich angehakten Aufgaben. Eine ID, die keine Aufgabe nennt, wird ignoriert. |

Ein **Prompt** hat drei Felder, keines davon leer:

| Feld | Bedeutung |
| --- | --- |
| `id` | Wird von folio gesetzt, wenn die Aufgabe hinzugefügt wird. Schreibst du eine Aufgabe von Hand, genügt jeder Text, den keine andere Aufgabe verwendet. |
| `title` | Was der Bereich auflistet. |
| `prompt` | Was dem Modell zur Seite aufgetragen wird. |

Eine **Verbindung** hat diese Felder:

| Feld | Bedeutung |
| --- | --- |
| `id` | Beliebiger Text, den keine andere Verbindung verwendet; nicht leer. |
| `name` | Der Name, den der Bereich zeigt; nicht leer. |
| `kind` | `"anthropic"` sendet per POST an `<baseURL>/messages`, `"openai"` an `<baseURL>/chat/completions`. `"copilot"` führt die GitHub Copilot CLI aus, die installiert und angemeldet sein muss. |
| `baseURL` | Die Basis-URL (`http://` oder `https://`) oder der ganze Endpunkt: Der obige Pfad wird nur ergänzt, wenn er fehlt. Leer bei `"copilot"`. |
| `model` | Das Modell, das angefragt wird, so benannt, wie der Anbieter es nennt; nicht leer. |
| `key` | Der API-Schlüssel. Ein lokales Modell braucht meist keinen, ebenso wenig `"copilot"`, wo ein GitHub-Token an dieser Stelle statt des angemeldeten Benutzers verwendet wird. Standard `""`. Auf der Config-Seite wird der Schlüssel als `(stored key, not shown)` angezeigt; lass das stehen, um den Schlüssel zu behalten. |

### web

Ältere Versionen hielten die Lauschadresse hier. Sie gehört jetzt in die `folio.yml` des Projekts; ein `web`-Feld, das noch in dieser Datei steht, wird ignoriert.
