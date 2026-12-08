# Schnellstart

Der kürzeste Weg zu jedem ersten Schritt. Die übrigen Themen haben die Einzelheiten.

## folio installieren

- **Windows:** `folio_<version>_windows_setup.exe` aus dem neuesten Release auf GitHub herunterladen und ausführen. Es braucht keine Administratorrechte und legt **Foolscap Folio** im Startmenü an.
- **macOS und Linux:** `brew install christophberger-ailab/tap/folio`.
- **Windows mit Scoop:** `scoop bucket add folio https://github.com/christophberger-ailab/scoop-bucket`, danach `scoop install folio`.
- **Von Hand:** das Programm für dein System aus einem Release entpacken und `folio` in den `PATH` legen.

`folio upgrade` bringt folio später auf den neuesten Stand oder verweist auf den Paketmanager, der es installiert hat.

## Ein Projekt öffnen

```sh
folio web pfad/zum/projekt
```

Oder `folio web` irgendwo starten und in der oberen Leiste `Open` drücken: den Ordner des Projekts wählen oder eines aus der Liste Recent. `From a repository…` im selben Dialog klont ein Git-Repository und öffnet es. Siehe [Projekte öffnen](projects.md).

## Ein neues Projekt anlegen

```sh
mkdir handbuch
cd handbuch
folio init
folio web
```

In einem leeren Ordner beginnt `folio init` ein neues Projekt: eine Startseite, eine `folio.yml` und eine `_brand.yml`. Jeder Ordner mit Seiten, den du hinzufügst, wird ein Thema. `folio init --demo` schreibt stattdessen ein Demoprojekt: ein Thema `handbook`, das den Baum erklärt, und ein Thema `showcase` mit einem Beispiel für jede Markdown-Erweiterung. In einem Ordner mit Markdown-Seiten schreibt `folio init` nur `folio.yml` und `_brand.yml`, mit jedem Inhaltsordner als Thema.

Öffnest du in `folio web` einen Ordner ohne `folio.yml`, bietet der Editorbereich `Start a new project here` an und, in einem leeren Ordner, `Create a demo project here`.

Jede Seite beginnt mit Front Matter:

```markdown
---
title: Installation
order: 2
---

# Installation
```

## Die Markdown-Erweiterungen von folio

### Blöcke und Spans

Ein umzäunter Block oder ein Span in eckigen Klammern mit einer Klasse bleibt nur in den Formaten und Zielgruppen erhalten, die die Klasse zeigen:

```markdown
::: admin
Nur für die Zielgruppe `admin`.
:::

Probiere es in der API-Konsole aus [(nur Entwickler)]{.dev}.

- Punkt 1
[- Punkt 2 nur für Admins]{.admin}
- Punkt 3
```

Eine Klasse, die kein Format und keine Zielgruppe in `folio.yml` unter `show:` aufführt, ist eine gewöhnliche Klasse zum Gestalten.

### Callouts

```markdown
::: {.callout-tip title="Oft speichern"}
`folio web` speichert beim Tippen.
:::
```

Die Typen sind `note`, `tip`, `warning`, `important` und `caution`. `collapse="true"` klappt den Callout unter seinen Titel zusammen, `appearance="simple"` lässt die Schattierung weg, `icon=false` das Symbol. `color` (oder `foreground-color`) färbt den Rahmen des Callouts, `background-color` den Grund seines Titels, bei einem Callout ohne Titel den seines Texts: `::: {.callout background-color=gold}`.

### Querverweise

Ein Link auf eine Überschrift oder eine Abbildung über ihren Schlüssel setzt Nummer und Namen des Ziels ein:

```markdown
## Installation {#install}

Siehe [](#install), [](#install){.name}, [](#install){.number} oder [diesen Abschnitt](#install).
```

Eine Überschrift ohne eigenen Bezeichner hat ihren Text als Schlüssel, kleingeschrieben, Leerzeichen als Bindestriche, Sonderzeichen weggelassen: `## Die (nicht so ferne) Zukunft` ist `#die-nicht-so-ferne-zukunft`. Umlaute bleiben, `## Einführung` ist `#einführung`, aber auch `#einfuehrung` und `#einfuhrung` finden sie. Für eine andere Seite steht deren `id:` (oder ihr Pfad) davor: `[](#install:overview)`.

### Textfarbe

```markdown
Eine [Warnung]{color=#d81a1a} und ein [Hinweis]{color=seagreen}.
Eine [markierte Stelle]{background-color=yellow}, [Weiß auf Marineblau]{foreground-color=white background-color=navy}.
```

`color` (oder gleichbedeutend `foreground-color`) und `background-color` eines Spans sind `#rgb`, `#rrggbb` oder ein Web-Farbname wie `crimson`. Sie färben den Text und den Grund dahinter auf der Website, im DOCX und im PDF und in der Vorschau; ein Link im Span behält die Linkfarbe.

### Bildgröße

```markdown
![Die Karte](images/karte.png){width=50%}
![](images/logo.svg){height=2cm}
```

Größen nehmen `cm`, `mm`, `in`, `pt`, `px` (die Vorgabe), `em` oder `%`. Mit Breite oder Höhe allein folgt das andere dem Seitenverhältnis. Ein Bild mit Alt-Text allein in seinem Absatz ist eine Abbildung, mit dem Alt-Text als Bildunterschrift.

### Definitionslisten

```markdown
Callout
: Ein Kasten, der auf einen Hinweis, einen Tipp oder eine Warnung aufmerksam macht.

Span
: Ein Text in eckigen Klammern mit Attributen, `[Text]{.klasse}`.
```

Eine Definition kann mehrere Absätze haben; diese werden um vier Leerzeichen eingerückt.
