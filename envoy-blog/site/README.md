# Blog site (Jekyll)

Source for the published blog. Working notes and the outline live one level up and are not published.

## Write a post
1. Copy `../post-template.md` to `_posts/YYYY-MM-DD-short-title.md`.
2. Link code with `{% include src.html path="source/..." line=123 %}`. It builds a permalink at the pinned Envoy commit from `_config.yml`.
3. Use `_drafts/` for anything unfinished; drafts are only shown with `--drafts`.

## Preview locally
Needs Ruby 3.x (the macOS system Ruby 2.6 is too old).
```
cd envoy-blog/site
bundle install
bundle exec jekyll serve --drafts
```
Then open http://127.0.0.1:4000/studious-enigma/

## Preview with the same build CI uses
No local Ruby needed; needs Docker running:
```
docker run --rm -v "$PWD":/github/workspace \
  -e INPUT_SOURCE=./envoy-blog/site -e INPUT_DESTINATION=./envoy-blog/site/_site \
  -e INPUT_FUTURE=false -e INPUT_VERBOSE=false -e INPUT_TOKEN=x \
  -e GITHUB_WORKSPACE=/github/workspace -e GITHUB_REPOSITORY=prembhaskal/studious-enigma \
  -e PAGES_REPO_NWO=prembhaskal/studious-enigma -e JEKYLL_GITHUB_TOKEN=x \
  ghcr.io/actions/jekyll-build-pages:v1.0.13
```
Output lands in `envoy-blog/site/_site/` (git-ignored).

## Publishing
`.github/workflows/envoy-blog-pages.yml` builds this folder and deploys it on every push to `main`
that touches `envoy-blog/site/**`. The repo's Pages source must be set to "GitHub Actions"
(Settings > Pages, or `gh api -X PUT repos/prembhaskal/studious-enigma/pages -f build_type=workflow`).
Site URL: https://prembhaskal.github.io/studious-enigma/
