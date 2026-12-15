# Evidence

Every test run the website shows is recorded here. `./record.sh` copies this module to a temporary directory, runs the cases and writes the output to `../assets/evidence`, and the counts the homepage names to `../data/figures.json`.

Some suites fail or check nothing on purpose. This is a module of its own, so the repository's tests do not run them. Run the script again after a release, and read the diff: a page that shows a line the output no longer has stops the site from building.
