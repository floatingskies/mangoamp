# Mangoamp website

The public site for Mangoamp, built with
[Rust on Rush](https://github.com/floatingskies/trails-and-rush). It lives in
`website/`; the deploy workflow is `.github/workflows/pages.yml` at the root.

## Preview

```bash
# once: install the rush binary
cargo install --git https://github.com/floatingskies/trails-and-rush \
  --path rust-on-rush rush

cd website
rush serve            # http://127.0.0.1:4000
```

## Build

```bash
cd website
rush build                       # local, links start at /
rush build --base-url /mangoamp  # GitHub Pages project site
```

The output lands in `website/dist/`. `rush build` writes pretty URLs,
`404.html`, `.nojekyll`, `sitemap.xml`, and a copy of `public/`.

## Layout

```
website/
├── config/routes.toml            # base_url, title, routes
├── app/
│   ├── controllers/*.toml        # one per route: template + data
│   ├── models/news.toml          # news collection
│   └── views/
│       ├── layouts/application.html
│       ├── partials/{nav,footer}.html
│       └── pages/{home,stations,news,news_show,install,404}.html
├── content/news/*.md             # release notes, newest first
└── public/assets/{style.css,app.js}
```

To add a news entry, drop a Markdown file in `content/news/` with `title`,
`date`, `tags`, and `summary` front matter. The file name becomes the URL slug.

## Publish

The site goes to <https://floatingskies.github.io/mangoamp/>. The workflow runs
on every push to `main`, builds with `--base-url /mangoamp`, and deploys `dist/`
through GitHub Pages. In the repository, set **Settings → Pages → Source** to
**GitHub Actions** once.
