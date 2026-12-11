# Releasing the VS Code extension

Pushing a version tag (`v0.1.0`) runs [the release workflow](.github/workflows/release.yml).
It tests everything, builds one `.vsix` per platform (each with its own
`zaxis` inside), and publishes them:

- to the **Visual Studio Marketplace**, through Trusted Publishing: the
  Marketplace trusts that workflow in this repository, so no token is stored
  anywhere;
- to **Open VSX** (the registry VSCodium and Cursor use), once you turn it on;
- as a **GitHub release**, with the `.vsix` files attached.

## Once: the Marketplace

1. Open <https://marketplace.visualstudio.com/manage> and choose **Sign in
   with GitHub**, so the publisher belongs to your GitHub account.
2. **Create publisher**: ID `junesdata` (it must match `publisher` in
   `editors/vscode/package.json`, and can't be changed later); Name `Andrei
   Necula`, or whatever should show under the extension's title.
3. In the publisher, open **Trusted Publishing**, expand **Create**, and enter:

   | Field | Value |
   | --- | --- |
   | Policy name | `Release workflow` |
   | Repository owner | `4kaws` |
   | Repository | `z-axis` |
   | Workflow | `release.yml` |
   | Environment | leave empty |

## Once, optional: Open VSX

Open VSX publishes a new extension's first version with a token; later ones
can use Trusted Publishing like the Marketplace.

1. Sign in at <https://open-vsx.org> with GitHub (account icon, top right).
2. Make an Eclipse account at <https://accounts.eclipse.org/user/register>
   with the same GitHub username, then on your open-vsx.org profile choose
   **Log in with Eclipse** and sign the **Publisher Agreement**.
3. Create a token at <https://open-vsx.org/user-settings/tokens>. The first
   release uses it to claim the namespace `junesdata` (the publisher ID).
4. On GitHub, in this repository's **Settings → Secrets and variables →
   Actions**: add the secret `OVSX_PAT` (the token), and on the **Variables**
   tab the variable `OPEN_VSX` = `true`.
5. After the first release, to stop using the token: Open VSX accepts a
   trusted publisher only for an extension that exists, from the
   namespace's owner, and creating a namespace makes you only a
   contributor. So first claim ownership of `junesdata` by opening an issue
   at <https://github.com/EclipseFdn/open-vsx.org/issues/new/choose> (this
   also marks the extension as verified). Once it's granted, add this
   workflow at <https://open-vsx.org/user-settings/trusted-publishers>
   (owner `4kaws`, repository `z-axis`, workflow `release.yml`), then
   delete the token on open-vsx.org and the `OVSX_PAT` secret.

## Each release

1. Raise `version` in `editors/vscode/package.json` and say what changed in
   `editors/vscode/CHANGELOG.md`. Commit.
2. Tag the commit with the same version and push both:

   ```sh
   git tag v0.1.0
   git push origin main v0.1.0
   ```

3. Follow it in the repository's **Actions** tab. The Marketplace step waits
   until the Marketplace lists every platform's package (each is checked
   for a few minutes first), so when it passes, the new version is already
   in VS Code's Extensions search.

If a step fails, fix it and choose **Re-run jobs**: versions already
published are skipped. The tag must match `version`, or the workflow stops
before publishing anything.

To check a package before tagging, `go run ./scripts/vsix -target all` builds
them into `dist/`; the same checks the Marketplace makes (publisher ID,
version, PNG icon) run there first.
