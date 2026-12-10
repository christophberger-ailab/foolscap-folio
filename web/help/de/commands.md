# Die folio-Kommandozeile im Überblick

`folio web` ist einer von mehreren Befehlen. Sie arbeiten alle am selben Projekt.

```
folio <object> <subcommand> [flags] [args]
```

## Globales Flag

| Flag              | Umgebungsvariable | Standard | Bedeutung             |
| ----------------- | ----------------- | -------- | --------------------- |
| `--project`, `-p` | `QM_PROJECT`      | `.`      | Pfad zum Dokumentbaum |

## Befehle

| Befehl                                     | Was er tut                                                                                                                |
| ------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------- |
| `folio render [<topic>…]`                  | rendert die Matrix aus Thema × Format × Zielgruppe des Projekts (`--draft` rendert einen Entwurf zur Prüfung) |
| `folio publish <destination>…` | kopiert die gerenderte Ausgabe zu den Zielen, die `folio.yml` unter `publish:` nennt |
| `folio init` | schreibt eine `folio.yml` und `_brand.yml` für einen Markdown-Baum, oder beginnt ein neues Projekt (`--demo`: das Demoprojekt) in einem leeren Ordner |
| `folio migrate`                            | schreibt `folio.yml` aus den alten `_quarto*.yml`-Dateien des Projekts (`--dry-run` gibt sie aus, `--force` überschreibt) |
| `folio lint [<topic>]`                     | prüft die `.md`- und `.qmd`-Quellen: nicht geschlossene `:::`-Fences, überzählige h1-Überschriften, Querverweise ohne Ziel und Abbildungen, auf die nicht verwiesen werden kann |
| `folio web [<path>]`                       | startet die lokale Oberfläche zum Sortieren, Bearbeiten und Rendern (`--browser` öffnet sie im Browser) |
| `folio preview [<path>]` | stellt die Website bereit und aktualisiert sie, sobald sich Seiten ändern (`--draft` wie bei `folio render`) |
| `folio upgrade` | installiert die neueste Version von folio (Alias `folio update`; `--check` meldet nur, `--yes` fragt nicht) |

Jeder Befehl kennt `--help`, das seine Flags und Argumente auflistet.

## In dieser Hilfe

- [Projekte öffnen](projects.md) behandelt `folio web`.
- [Rendern](render.md) ist die Web-Variante von `folio render`.

Zurück zum [Inhalt](index.md).
