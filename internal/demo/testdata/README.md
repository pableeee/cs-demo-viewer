# Test demos

One real round of a public FACEIT match on de_nuke (2023), in the two formats that hold
binary data:

| File | What it is |
|---|---|
| `nuke-round.dem.gz` | Ticks 11521–18000 of the demo: the end of the warmup and round 1, with a bomb plant at A. Cut with `cutdemo`, gzipped |
| `nuke-round.csraw2.tar` | The same cut converted with `go-cs-metrics convert` (schema 2.4.0) |

The round comes out as in the whole demo. Messages the parser does not use (player inputs,
voice, chat, sounds, decals) were removed to get from 20 MB to 2.6 MB.

What they do **not** have: flashbangs that blind someone, molotovs, a defuse or an explosion,
a side swap, a knife or void round, the lower level of a map in play for long, and the
`inventory` stream of `.csraw2.tar` (schema 2.5.0). The demo is from 2023, so it does not say
whether demos from the current version of the game can be read either.

## Making another one

```sh
go run ./internal/demo/testdata/cutdemo -from 11521 -to 18000 match.dem nuke-round.dem.gz
gunzip -k nuke-round.dem.gz
go-cs-metrics convert --dir . --tier test
```

`cutdemo` starts at the first full snapshot from `-from` on (there is one every 3840 ticks);
the rounds that start after it are complete.

## Source

`s2/broken_1.dem.gz` in <https://gitlab.com/markus-wa/cs-demos-2>, the test demos of
`demoinfocs-golang`:

> MIT License
>
> Copyright (c) 2017-2021 Markus Walther
>
> Permission is hereby granted, free of charge, to any person obtaining a copy
> of this software and associated documentation files (the "Software"), to deal
> in the Software without restriction, including without limitation the rights
> to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
> copies of the Software, and to permit persons to whom the Software is
> furnished to do so, subject to the following conditions:
>
> The above copyright notice and this permission notice shall be included in all
> copies or substantial portions of the Software.
>
> THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
> IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
> FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
> AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
> LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
> OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
> SOFTWARE.
