# Referenz: folio.yml

`folio.yml` konfiguriert ein folio-Projekt: in was es rendert (Formate), für wen (Zielgruppen) und aus welchen Ordnern (Themen). Sie liegt im Stammordner des Projekts. Jeder Schlüssel ist optional; ein Projekt ohne die Datei wird mit den hier beschriebenen Standardwerten gerendert.

## Die Datei

- **Name.** folio sucht in dieser Reihenfolge nach `folio.yml`, `_folio.yml`, `folio.yaml` und `_folio.yaml`, zuletzt nach `qm.yml`, dem Namen aus der Zeit, bevor folio folio hieß. Die erste gefundene wird verwendet.
- **Syntax.** Die Datei ist YAML. Empfohlen ist der Blockstil, den folio schreibt und diese Hilfe zeigt; der Flussstil (`{key: value}`, `[a, b]`) wird ebenfalls gelesen.
- **Prüfung.** Ein unbekannter Schlüssel, ein Wert der falschen Art, ein Ausgabetyp, den folio nicht schreiben kann, und ein Name, der sich auf ein nicht definiertes Format, eine nicht definierte Zielgruppe oder ein nicht definiertes Thema bezieht, sind Fehler und werden mit Datei und Zeile gemeldet. folio weigert sich, mit einer fehlerhaften Datei zu rendern, statt zu raten.
- **Reihenfolge.** Formate, Zielgruppen, Themen und Publish-Ziele sind Maps, bei denen die Reihenfolge zählt: In dieser Reihenfolge listet `folio web` sie auf, und in dieser Reihenfolge führt ein Rendern sie aus.
- **Leere Einträge.** Ein Map-Eintrag darf leer sein (`std:` oder `std: {}`). Eine einfache Liste von Namen (`- std`, `- admin` unter `audiences:`) ist dasselbe wie eine Map leerer Einträge.

### Ohne folio.yml

Ein Projekt ohne die Datei wird gerendert, als stünde darin:

- ein Format, `web`, eine Website;
- eine Zielgruppe, `all`;
- ein Thema je Ordner der obersten Ebene, der eine `.md`- oder `.qmd`-Seite enthält, benannt wie der Ordner.

Hat das Projekt keine solchen Ordner, aber Seiten in seinem Stammordner, ist der ganze Baum ein Thema, benannt nach dem Projektordner, gerendert zu einer Website, einem DOCX und einem PDF.

### Die lokale Datei

`folio-local.yml` (oder `_folio-local.yml`, `folio-local.yaml`, `_folio-local.yaml`) neben `folio.yml` enthält Einstellungen nur für diesen Rechner und soll aus der Versionskontrolle herausbleiben. Sie wird über `folio.yml` gelegt, bevor die Datei gelesen wird: Maps werden Schlüssel für Schlüssel zusammengeführt, und jeder andere Wert in der lokalen Datei (ein Text, eine Zahl, eine Liste) ersetzt den in `folio.yml`. Ein typischer Fall ist ein eigener Port:

```yaml
web:
  port: 8299
```

## Beispiel

```yaml
title: IT-Handbuch
lang: de
footer: "{title} · {date}"
ignore:
  - "_*"
  - ".*"
vars:
  product: Platform 3

formats:
  web:
    type: html
    show:
      - explanation
    numbered_figures: true
  handout:
    type:
      - docx
      - pdf
    toc: true
    template: assets/templates/Template.docx

audiences:
  std: {}
  admin:
    title: Admins
    show:
      - admin
    vars:
      suffix: _ADMIN

topics:
  onboarding:
    cover: "assets/covers/onboarding{suffix}.png"
  sysadmin:
    folder: systemadministration
    audiences:
      - std

web:
  port: 8200
preview:
  port: 8300

publish:
  site:
    type: ssh
    host: www.example.com
    path: /var/www/handbuch
    formats:
      - web
  share:
    type: folder
    path: /mnt/share/handbuch
    formats:
      - handout
```

## Schlüssel der obersten Ebene

| Schlüssel | Typ | Standard | Bedeutung |
| --- | --- | --- | --- |
| `title` | Text | keiner | Der Titel des Projekts. Zugleich die Variable `{title}`, sofern `vars` keine definiert. |
| `lang` | Text | keiner | Die Sprache des Inhalts, etwa `en`, `de` oder `pt-BR`. Sie bestimmt die Callout-Titel, die Präfixe „Teil“, „Kapitel“ und „Abbildung“ und das Datumsformat. |
| `output` | Pfad | `_output` | Der Ordner, unter den jedes Format schreibt, relativ zum Projektstamm. Er bleibt stets außerhalb des Seitenbaums und der Renders. |
| `vars` | Map von Texten | keine | Projektvariablen; siehe [Variablen und Platzhalter](#variablen-und-platzhalter). |
| `footer` | Text | keiner | Der Text am Fuß jeder Seite einer Website, in Markdown, mit Platzhaltern. Ein Format kann einen eigenen haben. |
| `ignore` | Liste von Mustern | keine | Pfade, die Renders, Vorschauen und `folio web` auslassen, geschrieben wie die Zeilen einer `.gitignore` (`_*`, `drafts/`, `!keep.md`). `folio init` schreibt `"_*"` und `".*"`. Der Ausgabeordner, `_build` und `.git` bleiben immer außen vor. |
| `assets` | Map | siehe [assets](#assets) | Wo die Bilder, Stylesheets, Schriften, Logos und Vorlagen des Projekts liegen. |
| `formats` | Map | `web` (`type: html`) | Die Ausgabeformate; siehe [formats](#formats). |
| `audiences` | Map | `all: {}` | Die Zielgruppen; siehe [audiences](#audiences). |
| `topics` | Map | eines je Inhaltsordner | Die Themen; siehe [topics](#topics). |
| `bundles` | Map | keine | Themen, die zusammen als ein Buch gerendert werden; siehe [bundles](#bundles). |
| `web` | Map | `localhost`, Port 8199 | Wo `folio web` lauscht; siehe [web und preview](#web-und-preview). |
| `preview` | Map | `localhost`, Port 8198 | Wo `folio preview` lauscht. |
| `publish` | Map | keine | Wohin `folio publish` die Ausgabe kopiert; siehe [publish](#publish). |

## formats

Jeder Eintrag von `formats` ist ein Ausgabeformat, benannt mit einem Namen deiner Wahl. Ein Rendern erzeugt einen Punkt der Matrix *Thema × Format × Zielgruppe*.

| Schlüssel | Typ | Standard | Bedeutung |
| --- | --- | --- | --- |
| `type` | Text oder Liste | aus dem Namen | Was das Format schreibt: `html` (eine Website), `docx`, `pdf` oder eine Liste aus `docx` und `pdf`, aus demselben Dokument geschrieben. `html` lässt sich nicht mit einem anderen Typ kombinieren. Ohne `type` ist ein Format namens `docx`, `word`, `handout` oder `handbook` DOCX, eines namens `pdf` PDF und jedes andere eine Website. |
| `show` | Liste von Klassen | keine | Die bedingten Klassen, die dieses Format behält; siehe [Bedingte Inhalte](#bedingte-inhalte). |
| `toc` | bool | `false` | Ein Inhaltsverzeichnis in ein Dokument aufnehmen. |
| `section_prefix` | bool | `false` | „Teil n:“ (in der Sprache des Projekts) vor die Titel der Abschnitte eines Dokuments setzen. |
| `chapter_prefix` | bool | `false` | „Kapitel n:“ vor die Titel der Kapitel eines Dokuments setzen. |
| `numbered_headings` | bool | `false` | Kapitel und die Überschriften darunter nummerieren: „1.2 Titel“. Eine Website nummeriert jedes Thema für sich. |
| `chapters_per_part` | bool | `false` | Kapitel innerhalb jedes Abschnitts nummerieren, nach der Nummer des Abschnitts: „Kapitel 2.1“, „2.1.3 Titel“. |
| `numbered_figures` | bool | `false` | Abbildungen durch ein Dokument oder das Thema einer Website nummerieren: „Abbildung 3: Beschriftung“. |
| `template` | Pfad | keiner | Ein Referenz-DOCX, dessen Formatvorlagen, Seiteneinrichtung, Kopf- und Fußzeilen die DOCX-Ausgabe übernimmt. |
| `dir` | Pfad | `<output>/<format name>` | Der Ordner, in den das Format schreibt, relativ zum Projektstamm oder absolut. Platzhalter erlaubt. Eine Website mit mehreren Zielgruppen schreibt je Zielgruppe eine Website in `<dir>-<audience>`, es sei denn, `dir` enthält einen Platzhalter, der sie auseinanderhält. |
| `file` | Text | `{topic}`, oder `{topic}-{audience}` bei mehreren Zielgruppen | Der Dateiname eines Dokuments, ohne Endung. Platzhalter erlaubt. |
| `css` | Liste von Pfaden | keine | Stylesheets, relativ zum Projektstamm, die eine Website nach ihren eigenen einbindet. Sie werden unverändert kopiert, daher muss eine `.scss`-Datei reines CSS sein. Nur für Websites. Platzhalter erlaubt. |
| `footer` | Text | der `footer` des Projekts | Die Seitenfußzeile für dieses Format. |
| `subpages` | bool | `false` | Jede Seite einer Website, die Unterseiten hat, endet mit einer Tabelle ihrer Unterseiten, als stünde am Ende ein `::: subpages`-Block; eine Seite mit eigenem `subpages`-Block hat die Tabelle stattdessen dort. Nur für Websites. |
| `topics` | Liste von Namen | alle | Die einzigen Themen, die dieses Format rendert. |
| `audiences` | Liste von Namen | alle | Die einzigen Zielgruppen, für die dieses Format rendert. |
| `vars` | Map von Texten | keine | Variablen dieses Formats. |

Eine Website deckt alle Themen, die sie darf, auf einmal ab und wird einmal je Zielgruppe gerendert. Ein Dokumentformat wird einmal je Thema und Zielgruppe gerendert.

## audiences

Jeder Eintrag von `audiences` ist eine Zielgruppe, benannt mit einem Namen deiner Wahl.

| Schlüssel | Typ | Standard | Bedeutung |
| --- | --- | --- | --- |
| `title` | Text | der Name | Die Bezeichnung, die `folio web` für die Zielgruppe zeigt. |
| `show` | Liste von Klassen | keine | Die bedingten Klassen, die diese Zielgruppe behält, außer ihrem eigenen Namen. |
| `vars` | Map von Texten | keine | Variablen dieser Zielgruppe. |

Die Variable `audience-template` hat eine besondere Bedeutung: Ein Ordner oder eine Seite, deren Name (ohne Endung) auf das `audience-template` einer anderen Zielgruppe endet, ohne Beachtung der Groß- und Kleinschreibung, wird in einem Rendern für diese Zielgruppe ausgelassen. Mit `audience-template: _ADMIN` unter den `vars` von `admin` erscheint die Seite `chapter1_ADMIN.md` nur in Renders für `admin`.

## topics

Jeder Eintrag von `topics` ist ein Inhaltsordner, der zu einem eigenen Buch gerendert wird. Wer Themen auflistet, legt sie fest: Ein später hinzugefügter Ordner wird erst zum Thema, wenn er aufgelistet ist. Ohne `topics` ist jeder Inhaltsordner der obersten Ebene eines.

| Schlüssel | Typ | Standard | Bedeutung |
| --- | --- | --- | --- |
| `folder` | Pfad | der Name | Der Inhaltsordner, relativ zum Projektstamm. |
| `title` | Text | der Titel der Indexseite des Ordners | Der Titel des Themas. |
| `cover` | Pfad | keiner | Ein Bild, das einem Dokument als Titelbild vorangestellt wird. Platzhalter erlaubt. |
| `formats` | Liste von Namen | alle | Die einzigen Formate, in die dieses Thema gerendert wird. |
| `audiences` | Liste von Namen | alle | Die einzigen Zielgruppen, für die dieses Thema gerendert wird. |
| `vars` | Map von Texten | keine | Variablen dieses Themas. |

**Das Thema `all`.** Ein Thema namens `all` ist kein Ordner. In der `folio.yml` mit eigenen `formats` und `audiences` deklariert, nimmt es jedes Thema in jede Website auf, an der es teilnimmt, worauf sich die einzelnen Themen auch beschränken. Auf der Kommandozeile bedeutet `--topic all` jedes Thema.

## bundles

Jeder Eintrag von `bundles` rendert mehrere Themen als eines, unter einem Namen nach Wahl: in einem Dokumentformat ein DOCX oder PDF mit jedem Thema als Band, in einem Website-Format eine Website nur dieser Themen. Ein Benutzerhandbuch und ein Administrationshandbuch werden so zu einem Buch:

```yaml
bundles:
  superguide:
    title: Superguide
    subtitle: Alles, was man wissen muss
    topics:
      - user
      - admin
```

| Schlüssel | Typ | Standard | Bedeutung |
| --- | --- | --- | --- |
| `topics` | Liste von Namen | Pflicht | Die Themen, in der Reihenfolge ihrer Bände. |
| `title` | Text | der Name | Der Titel auf dem Titelblatt des Dokuments und der Titel der Website. |
| `subtitle` | Text | keiner | Der Untertitel auf dem Titelblatt des Dokuments. |
| `cover` | Pfad | keiner | Ein Bild, das dem Dokument als Titelbild vorangestellt wird. Platzhalter erlaubt. |
| `formats` | Liste von Namen | alle | Die einzigen Formate, in die dieses Bündel gerendert wird. |
| `audiences` | Liste von Namen | alle | Die einzigen Zielgruppen, für die dieses Bündel gerendert wird. |
| `vars` | Map von Texten | keine | Variablen dieses Bündels. |

Das Dokument eines Bündels hat ein Inhaltsverzeichnis für alle Bände. Jeder Band beginnt mit dem Titelblatt seines Themas, wie es das eigene Dokument des Themas hat: dem `cover` des Themas, sonst der Vorlage `meta: coverpage` mit Titel und Untertitel des Themas. Darauf folgt eine eigene Seite mit dem Titel des Themas, größer gesetzt als der eines Teils, gefolgt von der Indexseite des Themas und dann seinen Teilen und Kapiteln, nummeriert wie im eigenen Buch des Themas. Ohne eigenes `cover` des Bündels wird sein vorderes Titelblatt aus der Vorlage `meta: bundle-coverpage` der `_brand.yml` gezeichnet, sonst aus `meta: coverpage`. Ein Thema, das nicht für eine Zielgruppe ist, fehlt im Bündel dieser Zielgruppe.

Ein Bündel wird wie ein Thema benannt: `folio render superguide` rendert es allein, und die `topics`-Liste eines Formats darf es nennen. Die Variable `{topic}` ist der Name des Bündels, ebenso `{bundle}`, sodass das Dokument standardmäßig als `superguide.pdf` geschrieben wird. Die Website eines Bündels kommt nach `<dir>-<bündel>` neben die Website des Projekts, sofern das `dir` des Formats keinen Platzhalter enthält. Der Name eines Bündels darf weder der eines Themas noch `all` sein.

## Bedingte Inhalte

Ein Block (`::: name`) oder Span (`[text]{.name}`), dessen Klasse *bedingt* ist, erscheint nur in manchen Renders:

- Eine **Formatklasse** ist eine, die der `show` irgendeines Formats nennt. Inhalt mit ihr bleibt erhalten, wenn das gerade gerenderte Format sie zeigt.
- Eine **Zielgruppenklasse** ist der Name einer Zielgruppe oder eine, die der `show` irgendeiner Zielgruppe nennt. Inhalt mit ihr bleibt erhalten, wenn die gerade gerenderte Zielgruppe diese ist oder sie zeigt.
- Inhalt mit beiden Arten muss beide Prüfungen bestehen. Klassen, die kein `show` nennt und die keine Zielgruppennamen sind, wirken sich nicht darauf aus, was erhalten bleibt.

## Variablen und Platzhalter

Variablen stammen aus diesen Quellen, wobei eine spätere die frühere überschreibt: den `vars` des Projekts, des Themas, der Zielgruppe, des Formats, dann der `_variables.yml` des Projekts (verschachtelte Schlüssel mit Punkten verbunden, `metadata.version`) und zuletzt dem eigenen Front Matter der Seite. folio ergänzt `topic`, `format`, `audience`, `today` (das aktuelle Datum), `now` (das aktuelle Datum mit Uhrzeit), `date` (das angegebene `date`, sonst das heutige) und `title` (aus dem obersten `title`, sofern keine Variable dieses Namens existiert). In Seiten, Footern, Titeln und Vorlagen werden `date`, `today` und `now` im Format der Variablen `date_format` (oder `date-format`) geschrieben: `iso` (der Standard, `2026-12-17` und `2026-12-17T14:42`) oder ein Muster aus `YYYY`, `YY`, `MON` (der Monatsname in der Sprache des Projekts), `MM`, `M`, `DD` und `D`, etwa `D. MON YYYY`; `now` hängt die Uhrzeit nach einem Leerzeichen an. In den Platzhaltern von `dir`, `file`, `css` und `cover` ist `today` immer JJJJ-MM-TT.

In Seiten fügen `{{< var name >}}` und `{{name}}` eine Variable ein. In der `folio.yml` dürfen die Werte von `dir`, `file`, `css`, `cover` und `footer` Platzhalter der Form `{name}` oder `{{name}}` enthalten. Ein Platzhalter, der keine Variable nennt, ist in `dir`, `file` und `cover` ein Fehler; in Seiten, Footern, Titeln und Vorlagen bleibt er mit einer Warnung leer.

## assets

`assets` nennt die Ordner der Medien des Projekts. Asset-Ordner enthalten Medien und keine Seiten, daher sind sie nie Themen. Jeder Eintrag ist ein Pfad; `base` ist relativ zum Projektstamm, und jeder andere Eintrag ist relativ zu `base`, oder zum Projektstamm, wenn er mit `/` beginnt. Ein Pfad, der aus dem Projekt hinausführt, ist ein Fehler.

| Schlüssel | Standard | Enthält |
| --- | --- | --- |
| `base` | `assets` | Die folgenden Asset-Ordner. |
| `fonts` | `<base>/fonts` | Schriften. |
| `images` | `<base>/images` | Bilder; der Bereich `Images` von `folio web` listet diesen Ordner. |
| `logos` | `<base>/logos` | Logos. |
| `styles` | `<base>/styles` | Stylesheets. Die Vorschau-Stylesheets liegen in seinem Unterordner `folio`, ebenso `all.css`, das eine Website aller Themen einbindet. |
| `templates` | `<base>/templates` | DOCX-Referenzvorlagen. |

## web und preview

`web` ist, wo `folio web` lauscht, `preview`, wo `folio preview` lauscht. Gib jedem Projekt eigene Ports, um mehrere nebeneinander zu betreiben.

| Schlüssel | Typ | Standard | Bedeutung |
| --- | --- | --- | --- |
| `baseurl` | Text | `localhost` | `localhost` oder eine Loopback-Adresse wie `127.0.0.1`. Alles andere wird mit einer Warnung ignoriert: Nur `--addr` öffnet folio für andere Rechner. |
| `port` | Zahl | 8199 für `web`, 8198 für `preview` | Der TCP-Port, 1 bis 65535. |

Eine geänderte Adresse gilt ab dem nächsten Start.

## publish

Jeder Eintrag von `publish` ist ein Ziel, zu dem `folio publish` und der Bereich `Publish` die gerenderte Ausgabe kopieren, benannt mit einem Namen deiner Wahl. Das Veröffentlichen kopiert, was das letzte Rendern geschrieben hat; von sich aus rendert es nicht. Ist für ein Ziel noch nichts gerendert, fragt das Veröffentlichen, ob zuerst gerendert werden soll, und lässt dich Formate, Themen und Zielgruppen wählen: Der Bereich `Publish` zeigt die Auswahl des Render-Bereichs mit der Schaltfläche `Render and publish`, und `folio publish` fragt im Terminal. Dateien am Ziel, die die Ausgabe nicht enthält, bleiben unangetastet.

| Schlüssel | Typ | Standard | Bedeutung |
| --- | --- | --- | --- |
| `type` | `folder` oder `ssh` | erforderlich | Ein lokaler Ordner oder ein Ordner auf einem Host, der mit `ssh` erreicht wird. |
| `path` | Pfad | erforderlich | Der Ordner, in den kopiert wird: bei `folder` lokal, relativ zum Projektstamm; bei `ssh` auf dem Host. |
| `host` | Text | bei `ssh` erforderlich | Womit sich `ssh` verbindet: `user@example.com` oder ein Host-Alias aus `~/.ssh/config`. Bei einem Ziel vom Typ `folder` nicht erlaubt. Der Host braucht eine POSIX-Shell und `tar`. |
| `formats` | Liste von Namen | alle | Die Formate, deren Ausgabe an dieses Ziel geht. |
