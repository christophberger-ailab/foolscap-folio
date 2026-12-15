# Der Git-Bereich

Der Tab `Git` neben dem Editor zeigt den Git-Bereich mit den Änderungen seit dem letzten Commit (siehe [die Bereiche](panes.md)). Es führt das echte `git` aus, daher gelten deine Hooks, Credential Helper, Signierung und Konfiguration wie im Terminal. Eingabeaufforderungen sind nicht möglich; was ein Terminal braucht, schlägt mit einer Meldung fehl.

Ohne installiertes git funktioniert der Bereich trotzdem: folio erledigt dann dasselbe selbst. Hooks, Signierung und Credential Helper gelten dann nicht, und Sync mergt nicht: Haben beide Seiten neue Commits, meldet es das und überlässt den Branch git.

## Kein Git-Projekt

Liegt das Projekt nicht in einem Git-Arbeitsverzeichnis, sagt der Bereich das, statt Operationen anzubieten.

## Was du siehst

- Den Branch, seinen Upstream und wie viele Commits zu pushen oder im Rückstand sind.
- `Staged` listet auf, was der nächste Commit enthalten würde. `Not staged` listet auf, was er zurückließe. Eine Datei, die an beiden Stellen geändert ist, steht in beiden Listen.
- Jeder Eintrag zeigt seine Statusbuchstaben und seinen Pfad.

Der Bereich umfasst den ganzen Arbeitsbaum. Liegt dein Projekt in einem Unterordner eines größeren Repositorys, werden auch Dateien außerhalb des Projekts aufgelistet und können gestaged werden.

## Staging

- `Stage` und `Unstage` in einer Zeile wirken auf eine einzelne Datei.
- `Stage all` und `Unstage all` wirken auf eine ganze Liste.

## Committen und pushen

- Tippe eine Nachricht in `Commit message` und drücke `Commit` oder `Strg+Enter` (`Cmd+Enter` auf dem Mac). Das Feld nimmt mehrere Zeilen auf: einen Betreff, eine Leerzeile und einen Text. Committen ist nur möglich, solange etwas gestaged ist, und eine Nachricht ist Pflicht.
- `Push` schiebt den Branch zu seinem Remote. Ein Branch ohne Upstream wird mit gesetztem Upstream gepusht.
- `⇅ Sync` holt vom Remote, spult über dessen neue Commits vor und pusht die eigenen des Branches. Es mergt und rebaset nie: Ein auseinandergelaufener Branch wird gemeldet und dem Terminal überlassen. Eine nicht committete Änderung überschreibt es nie.
- `↻ Refresh` liest den Arbeitsbaum erneut. Es fragt das Remote nicht ab.

Die Commit-Nachricht bleibt beim Stagen, Pushen und allem anderen in ihrem Feld, bis ein Commit gelingt.

Hast du dich beim [Öffnen eines Projekts aus einem Repository](projects.md) bei GitHub angemeldet, nutzen Push und Sync diese Anmeldung für github.com. Sonst verwendet git die Zugangsdaten, die du dafür eingerichtet hast.

Was git gesagt hat (Commit-Zusammenfassung, Push-Protokoll oder der Grund einer Ablehnung), wird unverändert angezeigt.

## Diffs

Klicke auf einen Pfad, um seinen Diff unter den Listen zu sehen. Er zeigt, wofür seine eigene Liste steht; eine Datei in beiden Listen hat also in jeder einen anderen Diff. Die Kopfzeile nennt die Datei, sagt `staged` oder `not staged` und zählt hinzugefügte und entfernte Zeilen. Neue, nicht verfolgte Dateien zeigen ihren gesamten Inhalt als hinzugefügt.

- `Open in editor` öffnet die Datei im Seiteneditor. Für gelöschte Dateien, Binärdateien und Dateien außerhalb des Projekts wird es nicht angeboten.
- `✕` schließt den Diff.
- Der Diff dient nur zum Lesen. Änderungen machst du im [Editor](editor.md).

Jede Operation leert den Diff, da die Datei in die andere Liste gewandert sein kann. Der Status wird gelesen, sobald der Bereich sichtbar wird, und nach jeder Operation, nie früher.

Zurück zum [Inhalt](index.md).
