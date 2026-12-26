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

## Publishing
Not set up yet. See the PR description for the open decision about GitHub Pages.
