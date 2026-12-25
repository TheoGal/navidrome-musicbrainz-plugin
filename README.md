<p align="center"><img src="docs/icon.svg" alt="MusicBrainz plugin icon" width="128"></p>

<h1 align="center">MusicBrainz plugin for Navidrome</h1>

> Vibe-coded: this plugin was written with AI (Claude), tested and directed by me.

A metadata agent that works without MusicBrainz tags. It finds your artists and albums on MusicBrainz by comparing names and album titles, then gets:

| Data | Source |
|---|---|
| Artist images | fanart.tv (with a free key), Wikimedia, Discogs (with a free token) |
| Artist bios | Wikipedia, Discogs (with a free token) |
| Album descriptions | Wikipedia |
| Album covers | Cover Art Archive, Discogs (with a free token) |
| Similar artists | ListenBrainz |
| Top songs | ListenBrainz (needs a free token) |

Discogs is only asked when the sources before it have nothing. It helps most with underground and electronic music, also for artists that aren't on MusicBrainz.

If a match isn't clear, it returns nothing instead of guessing.

## Install

Needs Navidrome 0.65.0 or later.

1. Download `musicbrainz.ndp` from the [latest release](https://github.com/TheoGal/navidrome-musicbrainz-plugin/releases/latest) and put it in your Navidrome plugins folder. Don't rename it.
2. In Navidrome, open the plugin's settings, allow an admin user, save, and turn on **Enabled**.
3. Add `musicbrainz` to `Agents` in `navidrome.toml` and restart. Agents are asked in order, so put it last to only fill gaps:

   ```toml
   Agents = "apple-music,deezer,musicbrainz"
   ```

To retry artists that have no image yet, run this while Navidrome is running:

```
navidrome artwork reprocess --kind ar --source absent -c /etc/navidrome/navidrome.toml
```

## Settings

- **fanart.tv API key**: optional, from [fanart.tv](https://fanart.tv/get-an-api-key/)
- **ListenBrainz token**: needed for top songs, from [your ListenBrainz settings](https://listenbrainz.org/settings/)
- **Discogs token**: optional, use "Generate new token" in [your Discogs developer settings](https://www.discogs.com/settings/developers)
- **Languages**: Wikipedia languages in order of preference, for example `el,en`
- **Manual artist matches**: the right MusicBrainz ID for an artist that was matched wrong or not at all

## Good to know

- The first lookup of an artist or album can take a few seconds, because MusicBrainz allows one request per second. Matches are saved.
- An artist or album that wasn't found is tried again after 14 days.
- Several artists in one name, like "A, B & C", usually have no match.
- Updating the file turns the plugin off, so enable it again. Settings and matches are kept.

## Build

Needs Go, [TinyGo](https://tinygo.org/) and zip. `make build` creates `dist/musicbrainz.ndp`.

## License

GPL-3.0. Not affiliated with MusicBrainz, ListenBrainz or Navidrome.

Texts from Wikipedia are available under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/).

This application uses Discogs' API but is not affiliated with, sponsored or endorsed by Discogs. "Discogs" is a trademark of Zink Media, LLC.
