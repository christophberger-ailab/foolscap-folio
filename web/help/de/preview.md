# Die Markdown-Vorschau

Die Vorschau zeigt die Seite, die du bearbeitest, und aktualisiert sich beim Tippen. Hole sie mit ihrem Tab `Preview` nach vorn (siehe [die Bereiche](panes.md)).

Die Vorschau ist eine Näherung. Sie wird im Browser aus deinem Markdown gezeichnet und ist kein Rendering; für das echte Ergebnis nutze [Rendern](render.md).

## Was sie zeigt

- Ein Block ```` ```{mermaid} ```` wird als sein Diagramm gezeichnet, wie ein Rendern es zeichnet; ein einfacher Block ```` ```mermaid ```` bleibt Code.
- Quarto-Fenced-Divs (`::: name`) und Bracketed Spans (`[text]{.name}`) bekommen ihre Klasse, sodass dein eigenes CSS sie gestalten kann.
- `{{name}}` und `{{< var name >}}` zeigen ihre Werte aus der `folio.yml` (für das Thema der Seite) und der `_variables.yml`, wie ein Rendering sie auflöst.
- Ein Querverweis wie `[](#install)` zeigt Nummer und Namen seines Ziels, wie ein Rendering (siehe den [Schnellstart](quickstart.md)). Ein Klick darauf führt zum Ziel: Die Vorschau scrollt dorthin oder öffnet die Seite, auf der es steht.
- Wenn ein Format in der `folio.yml` `numbered_headings` oder `numbered_figures` setzt, zeigen Überschriften und Bildunterschriften ihre Nummern, wie die Website. Mit `section_prefix` oder `chapter_prefix` zeigen Teil- und Kapiteltitel ihr Präfix, etwa „Teil 2: “ oder „Kapitel 3: “; mit `chapters_per_part` werden die Kapitel in jedem Teil neu gezählt, „Kapitel 2.1: “. Eine Überschrift oder Abbildung, die noch nicht gespeichert ist, bekommt ihre Nummer, sobald die Seite gespeichert ist.
- Der Attributblock einer Überschrift, etwa `{.unnumbered}`, wird weggelassen, weil er das Rendering steuert und nicht zum Inhalt der Überschrift gehört. Überschriften in Codeblöcken bleiben unberührt.
- Eine Seite, die für eine Zielgruppe geschrieben ist, wird innerhalb des Divs dieser Gruppe angezeigt. Das gilt, wenn der Dateiname oder ein Ordner darüber auf eines der Zielgruppen-Suffixe endet, die folio kennt (der tiefste Name gewinnt). Das Stylesheet färbt und markiert dann die ganze Seite, wie es bei einem Block mit der Klasse dieser Gruppe geschieht. Das Frontmatter bleibt außerhalb des Divs.

## TODO-Markierungen

Ein `==TODO==` erscheint als gefüllte pinke `TODO`-Marke, in derselben Farbe, mit der der Editor es hervorhebt. Ein TODO in einem HTML-Kommentar wird nicht dargestellt, daher zeigt die Vorschau an der Stelle des Kommentars eine umrandete Marke; fährst du mit der Maus darüber, siehst du den Kommentar.

## Bilder

Bilder werden aus deinem Projekt geladen.

- Ein Pfad, der mit `/` beginnt, etwa `/assets/images/x.png`, ist relativ zum Projektstamm.
- Jeder andere Pfad ist relativ zum Ordner der Seite.
- Ausgeliefert werden nur Bilddateien innerhalb des geöffneten Projekts.
- Ein Bild allein in seinem Absatz (Leerzeile davor und danach) zeigt seinen Alt-Text als Beschriftung darunter. Ein Bild im Fließtext oder ohne Alt-Text bekommt keine Beschriftung.
- Fahre mit der Maus über ein Bild, um seinen Pfad so zu sehen, wie er auf der Seite steht. Hat das Bild einen Markdown-Titel, steht dieser zuerst.
- Klicke auf ein Bild, um es in voller Größe über der App zu sehen. Ein weiterer Klick oder Escape schließt es.
- Doppelklicke auf ein Bild, um es in deinem [Bildeditor](external-editor.md) zu öffnen. Wenn du in diesem Programm speicherst, übernimmt die Vorschau die neue Version innerhalb weniger Sekunden.
- `↻ Reload` zeigt Bilder so, wie sie auf der Platte liegen, auch wenn du eines unter demselben Namen ersetzt hast.

## Tabellen

Bearbeite eine Tabelle direkt in der Vorschau. Ein Rechtsklick auf eine Zelle öffnet ein Menü, das Zeilen und Spalten einfügt, verschiebt und löscht; was an dieser Zelle nicht geht, etwa die Kopfzeile verschieben, ist ausgegraut. Ein Doppelklick auf eine Zelle, oder `Edit cell…`, bearbeitet ihr Markdown in einem Feld darüber: `Enter` oder ein Klick daneben schreibt es, `Escape` verwirft es. Ein getipptes `|` wird für dich maskiert.

Jede Änderung schreibt die Tabelle im Editor neu, mit ausgerichteten Spalten und erhaltener Ausrichtung. Das Rückgängig des Editors nimmt sie zurück.

## Kommentare

Eine im [Editor](editor.md) kommentierte Stelle wird hervorgehoben, auch wenn sie über mehrere Absätze reicht. Fahre mit der Maus darüber, um den Kommentar zu lesen, wer ihn wann geschrieben hat, und die Antworten darauf; ein Klick setzt den Cursor im Editor an den Anfang des Kommentars, sodass du ihn bearbeiten kannst. Ein Kommentar innerhalb von Code wird als Code angezeigt.

## Scrollen

Editor und Vorschau scrollen gemeinsam: Bewegst du eines von beiden, springt das andere zur selben Stelle der Seite. Die Vorschau bleibt auch beim Tippen beim Editor.

## Zurück und Vorwärts

Unter der Vorschau gehen `←` und `→` zurück und vorwärts durch die Seiten, die du geöffnet, und die Querverweise, denen du gefolgt bist, wie in einem Browser. Zurück führt an die Stelle der Seite, an der du sie verlassen hast. Der Tooltip jeder Schaltfläche nennt die Seite, zu der sie führt.

## Previous und Next

Unter der Vorschau öffnen `◀ Previous` und `Next ▶` die Seite vor oder nach der aktuellen, in der Reihenfolge des [Seitenbaums](tree.md). Der Tooltip jeder Schaltfläche nennt die Seite. An beiden Enden des Projekts ist die Schaltfläche deaktiviert.

## Eigenes CSS

Die Vorschau wird mit den Stylesheets des Projekts in `assets/styles/folio` gestaltet (oder in `folio/` im Stilordner, den `assets` in der `folio.yml` nennt). Hat das Projekt mehr als eines, wechselt ein Dropdown unter der Vorschau zwischen ihnen. Die Wahl wird gemerkt, und die Vorschau lädt neu, um sie anzuwenden. Wie du die Stylesheets schreibst, steht unter [Konfigurationsseiten und Einstellungsdatei](settings.md).

Zurück zum [Inhalt](index.md).
