# Quotes

`termo quote` shows a short verse, hadith or saying as a notification every so often, to keep you going while you work. It shows on top of whatever app you're in, with a soft sound (Tink), and stays for 10 seconds.

```
$ termo quote
  Quotes       on
  Every        30m to 1h30m, at random
  Quiet hours  none
  Shows as     stays 10s, sound Tink
  Next         today 14:52 · in 41m
  Collection   300 quotes, 212 left this round
```

Quotes are shown by the [background daemon](../README.md#background-daemon). Install it once with `termo daemon install`, and run it again after updating termo.

## Staying on screen

macOS hides a normal notification banner after about 5 seconds, and programs can't change that. So quotes use [alerter](https://github.com/vjeantet/alerter), which shows an alert that stays until it's closed, and termo closes it after 10 seconds:

```sh
brew install vjeantet/tap/alerter
termo quote now
```

The first time, macOS asks whether alerter may send notifications: choose Allow. alerter is listed as its own app in System Settings → Notifications, so reminders keep their normal banners.

Without alerter, quotes fall back to a normal banner.

## How it works

- The time between quotes is random within the interval, so they don't become background noise.
- Nothing repeats until the whole collection has been shown once. Then it's shuffled and starts again.
- If your Mac was asleep when a quote was due, you get one quote when it wakes up, never a burst.
- The notification title is the source, such as `سورة الشرح: 5-6` or `رواه البخاري (6465)`, and the body is the text itself.
- Every text fits in a notification, about two lines.

## Commands

| Command | What it does |
|---|---|
| `termo quote` | Show the settings and when the next quote shows |
| `termo quote on` / `off` | Start or stop showing quotes |
| `termo quote every <interval>` | How often, as a range like `30m-90m` or a fixed time like `1h` |
| `termo quote quiet <window>` | Daily hours with no quotes, like `00:00-08:00`. `termo quote quiet off` removes them |
| `termo quote now` | Show the next quote right away, to see how it looks |

## The collection

The collection is built into termo, so there's nothing to download. It has Quran verses, hadiths, sayings of scholars, poetry and proverbs about effort, patience, trust in God, hope and knowledge.

- Quran text is taken word for word from the [Tanzil](https://tanzil.net) Quran text (CC BY 3.0).
- Hadith text is taken from [fawazahmed0/hadith-api](https://github.com/fawazahmed0/hadith-api), with the chain of narrators removed. Only hadiths graded sahih or hasan are included, and the grade is part of the source for books other than Bukhari and Muslim.
- Sayings and poetry aren't checked against a primary source. Lines whose attribution isn't certain say `يُنسب`, and shortened ones say `بتصرف`.

### Changing the collection

The collection is generated, so Quran and hadith text is never typed by hand. Edit `scripts/quotes/spec.py`, which lists each verse or hadith by reference, then rebuild:

```sh
./scripts/quotes/fetch.sh
python3 scripts/quotes/build.py internal/quote/quotes.json
go install .
termo daemon install
```

The build stops if a phrase isn't found in the source, a hadith's grade isn't sahih or hasan, a text is too long for a notification, or two entries are the same.
