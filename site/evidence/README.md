# Evidence

Every test run the website shows is recorded here. `./record.sh` copies this module to a temporary directory, runs the cases and writes the output to `../assets/evidence`, and project counts to `../data/figures.json`.

Some suites fail or check nothing on purpose. This is a module of its own, so the repository's tests do not run them. To refresh the examples, update the gotest dependency in this module and run the script from a checkout with the corresponding release tag. The script runs the full cart demo in a temporary clone of that tag. Review the diff before committing the recordings. A missing line in a homepage demo stops the site build.
