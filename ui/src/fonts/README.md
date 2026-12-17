# The page's typefaces

The page draws in three families, served from bunki-core's own origin:
Zen Kaku Gothic New for the interface, M PLUS 1 Code for machine values and
Shippori Mincho B1 for the wordmark and titles. The seven files here are
subsets, one per family and weight, cut once by hand from the upstream files
named below. The build copies them into the page as they are; it fetches
nothing and runs no font tooling.

`../fonts.css` declares them. `../../test/fonts.test.ts` reads this file: it
checks each built file's SHA-256 against the one recorded here, decodes each
file's character map and compares it with the `Characters` line, and fails
when a word of the page or of bunki-core needs a character a file lacks. So
this file and the fonts change together.

## Licences

All three families are published under the SIL Open Font License 1.1, which
allows a subset to be redistributed with its licence. Each family's licence
text sits beside its files as `<family>-OFL.txt`, unchanged from upstream.
None of the three names a Reserved Font Name, so the subsets keep their
family names.

## Faces that borrow a file

Zen Kaku Gothic New draws U+0060 (the backtick), U+00A8, U+00B4 and U+00B8
as marks with no width, so each sits on the letter after it. `../fonts.css`
declares, after the family's own faces, one more Zen Kaku Gothic New face per
weight whose `unicode-range` is those four characters and whose file is
`m-plus-1-code-400.woff2` (for 400) or `m-plus-1-code-500.woff2` (for 500
and 700). No file is added; `../../test/fonts.test.ts` checks the faces and
that the files draw the four characters.

## Cutting a file again

The upstream files come from the `google/fonts` repository at commit
`ba225958c40ae6268a256861d80355a84b26e535`. Download the file an entry names,
check its SHA-256 against the entry, and run the entry's command with
fontTools 4.60.1 and brotli 1.1.0 installed (`pip install fonttools==4.60.1
brotli==1.1.0`). Subsetting isn't promised to give the same bytes again, so
record the new file's SHA-256 here.

To add a character, add it to `--unicodes` in the command and to the
`Characters` line, for every file that should draw it.

## Files

### zen-kaku-gothic-new-400.woff2

- Family: Zen Kaku Gothic New, weight 400
- Licence: zen-kaku-gothic-new-OFL.txt
- Upstream: https://raw.githubusercontent.com/google/fonts/ba225958c40ae6268a256861d80355a84b26e535/ofl/zenkakugothicnew/ZenKakuGothicNew-Regular.ttf
- Upstream version: 1.002
- Upstream SHA-256: b840cd07a67d89cacca44249ae49aa99ee7640eb5ce623be8d8983d6aabac801
- Tool: fontTools 4.60.1, brotli 1.1.0
- Command: `pyftsubset ZenKakuGothicNew-Regular.ttf --unicodes=U+0020-007E,U+00A0-00FF,U+2013,U+2014,U+2018,U+2019,U+201C,U+201D,U+2022,U+2026 --flavor=woff2 --output-file=zen-kaku-gothic-new-400.woff2`
- Characters: U+0020-007E, U+00A0-00FF, U+2013-2014, U+2018-2019, U+201C-201D, U+2022, U+2026
- SHA-256: 9a3938106344b3c72d7a2e3bba85df018bcd266741aa7453ff130aa8d8093b9c

### zen-kaku-gothic-new-500.woff2

- Family: Zen Kaku Gothic New, weight 500
- Licence: zen-kaku-gothic-new-OFL.txt
- Upstream: https://raw.githubusercontent.com/google/fonts/ba225958c40ae6268a256861d80355a84b26e535/ofl/zenkakugothicnew/ZenKakuGothicNew-Medium.ttf
- Upstream version: 1.002
- Upstream SHA-256: 651a3f7280b7f36262601ee76d8388a8dc4372dcc67aff025a608939a562b525
- Tool: fontTools 4.60.1, brotli 1.1.0
- Command: `pyftsubset ZenKakuGothicNew-Medium.ttf --unicodes=U+0020-007E,U+00A0-00FF,U+2013,U+2014,U+2018,U+2019,U+201C,U+201D,U+2022,U+2026 --flavor=woff2 --output-file=zen-kaku-gothic-new-500.woff2`
- Characters: U+0020-007E, U+00A0-00FF, U+2013-2014, U+2018-2019, U+201C-201D, U+2022, U+2026
- SHA-256: 42108a1d4fa942db8a54b5953b5a9b7057cfe7ebb70f9a05344783f5e8d8b2b9

### zen-kaku-gothic-new-700.woff2

- Family: Zen Kaku Gothic New, weight 700
- Licence: zen-kaku-gothic-new-OFL.txt
- Upstream: https://raw.githubusercontent.com/google/fonts/ba225958c40ae6268a256861d80355a84b26e535/ofl/zenkakugothicnew/ZenKakuGothicNew-Bold.ttf
- Upstream version: 1.002
- Upstream SHA-256: 0081cedabc4921982fcd061f845a005664ac7fb642af2dd34b4007bc63ccd235
- Tool: fontTools 4.60.1, brotli 1.1.0
- Command: `pyftsubset ZenKakuGothicNew-Bold.ttf --unicodes=U+0020-007E,U+00A0-00FF,U+2013,U+2014,U+2018,U+2019,U+201C,U+201D,U+2022,U+2026 --flavor=woff2 --output-file=zen-kaku-gothic-new-700.woff2`
- Characters: U+0020-007E, U+00A0-00FF, U+2013-2014, U+2018-2019, U+201C-201D, U+2022, U+2026
- SHA-256: 4ace6012ab3cedd643f09f23f77194206e430d8caeea9058d18ca9a36db5057d

### m-plus-1-code-400.woff2

The upstream file is a variable font, so the weight is fixed first.

- Family: M PLUS 1 Code, weight 400
- Licence: m-plus-1-code-OFL.txt
- Upstream: https://raw.githubusercontent.com/google/fonts/ba225958c40ae6268a256861d80355a84b26e535/ofl/mplus1code/MPLUS1Code%5Bwght%5D.ttf
- Upstream version: 1.005
- Upstream SHA-256: 5a8b90c4d0e46c0dfd11eb951303ddc6ab5fba1f77a2ff1184133eed271f9723
- Tool: fontTools 4.60.1, brotli 1.1.0
- Command: `fonttools varLib.instancer "MPLUS1Code[wght].ttf" wght=400 -o MPLUS1Code-400.ttf` then `pyftsubset MPLUS1Code-400.ttf --unicodes=U+0020-007E,U+00A0-00FF,U+2013,U+2014,U+2018,U+2019,U+201C,U+201D,U+2022,U+2026 --flavor=woff2 --output-file=m-plus-1-code-400.woff2`
- Characters: U+0020-007E, U+00A0-00FF, U+2013-2014, U+2018-2019, U+201C-201D, U+2022, U+2026
- SHA-256: 185746f746cca4a2a4a5531bab7483557ac761ce38a532caaa88f16151a27168

### m-plus-1-code-500.woff2

- Family: M PLUS 1 Code, weight 500
- Licence: m-plus-1-code-OFL.txt
- Upstream: https://raw.githubusercontent.com/google/fonts/ba225958c40ae6268a256861d80355a84b26e535/ofl/mplus1code/MPLUS1Code%5Bwght%5D.ttf
- Upstream version: 1.005
- Upstream SHA-256: 5a8b90c4d0e46c0dfd11eb951303ddc6ab5fba1f77a2ff1184133eed271f9723
- Tool: fontTools 4.60.1, brotli 1.1.0
- Command: `fonttools varLib.instancer "MPLUS1Code[wght].ttf" wght=500 -o MPLUS1Code-500.ttf` then `pyftsubset MPLUS1Code-500.ttf --unicodes=U+0020-007E,U+00A0-00FF,U+2013,U+2014,U+2018,U+2019,U+201C,U+201D,U+2022,U+2026 --flavor=woff2 --output-file=m-plus-1-code-500.woff2`
- Characters: U+0020-007E, U+00A0-00FF, U+2013-2014, U+2018-2019, U+201C-201D, U+2022, U+2026
- SHA-256: c1a08ed62cb1e304cb0477921a740e55f83bcd6fba2a127ffdb69b892130c3b7

### shippori-mincho-b1-600.woff2

The two Shippori Mincho B1 files also hold the wordmark's two characters,
U+5206 and U+5C90.

- Family: Shippori Mincho B1, weight 600
- Licence: shippori-mincho-b1-OFL.txt
- Upstream: https://raw.githubusercontent.com/google/fonts/ba225958c40ae6268a256861d80355a84b26e535/ofl/shipporiminchob1/ShipporiMinchoB1-SemiBold.ttf
- Upstream version: 3.110
- Upstream SHA-256: 2d0dfceb662d522c9dd643f6822e9af2def6b0a0186ed5cb303463d2ed8f5c06
- Tool: fontTools 4.60.1, brotli 1.1.0
- Command: `pyftsubset ShipporiMinchoB1-SemiBold.ttf --unicodes=U+0020-007E,U+00A0-00FF,U+2013,U+2014,U+2018,U+2019,U+201C,U+201D,U+2022,U+2026,U+5206,U+5C90 --flavor=woff2 --output-file=shippori-mincho-b1-600.woff2`
- Characters: U+0020-007E, U+00A0-00FF, U+2013-2014, U+2018-2019, U+201C-201D, U+2022, U+2026, U+5206, U+5C90
- SHA-256: 28bd1ac119f0ac230550ee805bf81e0498b15db0063f26540a26cdbb7d8ce2ee

### shippori-mincho-b1-700.woff2

- Family: Shippori Mincho B1, weight 700
- Licence: shippori-mincho-b1-OFL.txt
- Upstream: https://raw.githubusercontent.com/google/fonts/ba225958c40ae6268a256861d80355a84b26e535/ofl/shipporiminchob1/ShipporiMinchoB1-Bold.ttf
- Upstream version: 3.110
- Upstream SHA-256: d20f3981afb8bceda5fdf8f0fb29ba51eb21518644612ccd8a183e5bd433e25a
- Tool: fontTools 4.60.1, brotli 1.1.0
- Command: `pyftsubset ShipporiMinchoB1-Bold.ttf --unicodes=U+0020-007E,U+00A0-00FF,U+2013,U+2014,U+2018,U+2019,U+201C,U+201D,U+2022,U+2026,U+5206,U+5C90 --flavor=woff2 --output-file=shippori-mincho-b1-700.woff2`
- Characters: U+0020-007E, U+00A0-00FF, U+2013-2014, U+2018-2019, U+201C-201D, U+2022, U+2026, U+5206, U+5C90
- SHA-256: a0dddd2645b0ad7ef25b521aeff9da41f45506f488288084179727bb4eb1f7fb
