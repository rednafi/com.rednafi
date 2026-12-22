# Redowan's Reflections

Musings & rants on software. Find them at [rednafi.com].

## Local development

- Bootstrap. On macOS, this installs [Hugo] and the other tools with `brew`:

    ```sh
    make init
    ```

- Run the local server, then open [http://localhost:1313]:

    ```sh
    make dev
    ```

- Build the site and run the tests:

    ```sh
    make test
    ```

    [tests/README.md] lists the test files and the other test targets.

[rednafi.com]: https://rednafi.com
[hugo]: https://gohugo.io/
[tests/README.md]: tests/README.md
[http://localhost:1313]: http://localhost:1313
