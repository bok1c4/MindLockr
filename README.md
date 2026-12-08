# MindLockr

Desktop app that keeps secrets encrypted with OpenPGP in a folder on your own disk. Go, Wails, React, TypeScript.

`systems` · `Go` `Wails` `React` `OpenPGP` · [bok1c4.com](https://bok1c4.com/#work)

## What it is

MindLockr is a desktop app for keeping secrets encrypted in a folder on your own disk. It is built with [Wails v2](https://wails.io): a Go backend does the cryptography and file access, and a React + TypeScript frontend (built with Vite) is the UI. All encryption uses OpenPGP through the [`gopenpgp/v3`](https://github.com/ProtonMail/gopenpgp) library. Today the app can encrypt text with a passphrase, generate and store PGP key pairs, encrypt and sign a message for a recipient's public key, and decrypt and verify such messages. Several areas in the sidebar (Credentials, Wallet, Network, Personal, Notes, Backups) and the `routes/files` pages are placeholders with no working code yet.

## How it works

### Components

```mermaid
flowchart LR
  subgraph Frontend["frontend/ (React, Vite, zustand)"]
    UI["routes/ and components/"]
    Hooks["hooks/ (useGenKey, useSaveKey, useFolderPath, usePrivateKeyDecryption, ...)"]
    Bindings["wailsjs/go/* (generated bindings)"]
  end
  subgraph Backend["Go backend (main.go)"]
    Sym["symmetric_encryption / symmetric_decryption"]
    Hyb["hyb_enc / hyb_dec"]
    PGP["pgp_gen / pgp_dec"]
    FS["filesystem: Folder, en (KeyStore, EnRetrieve), pgp_fs"]
  end
  Disk[("Vault folder on disk")]
  UI --> Hooks --> Bindings -- "Wails bridge (JSON)" --> Backend
  Sym & Hyb & PGP -.-> Lib["gopenpgp/v3 crypto"]
  FS --> Disk
  PGP --> FS
```

- **`main.go`** creates one instance of each backend struct and passes them to `wails.Run` in `Bind`. Wails generates the TypeScript bindings in `frontend/wailsjs/go/`, so the frontend calls Go methods as async functions.
- **`server/cryptography/`**
  - `encryption/symmetric_encryption` (`EncryptAES`) and `decryption/symmetric_decryption` (`DecryptAES`): passphrase-only encryption.
  - `encryption/hyb_enc` (`EncryptAndSign`) and `decryption/hyb_dec` (`Decrypt`, `DecryptAndValidate`, `ValidateSignature`): public-key encryption with a signature.
  - `pgp/pgp_gen` (`GeneratePGPKeys`, `GenRSA`, `GenECC`): key-pair generation. `pgp/pgp_dec` (`DecryptPgpPrivKey`): unlocks a stored private key.
  - `cryptohelper`: maps OpenPGP algorithm IDs to names, plus PEM/x509 parsing helpers that nothing calls yet.
- **`server/filesystem/`**
  - `Folder`: a process-wide singleton holding the vault path. `SelectFolder` opens the native folder picker through the Wails runtime.
  - `en.KeyStore` writes encrypted items; `en.EnRetrieve` lists and reads them.
  - `pgp_fs` saves and lists key pairs.
- **Frontend state** uses `zustand` stores in `frontend/src/lib/store/`. The vault path is also kept in the webview's `localStorage` under `folderPath` and pushed to the backend with `UpdateFolderPath` at start-up.

### Vault layout

Everything lives under the folder the user picks:

```
<vault>/
  sym_lockr/<name>.key          passphrase-encrypted item (armored OpenPGP message)
  hyb_lockr/<name>.asc          message encrypted to a public key and signed
  pgp-keys/<name>/public.asc    armored public key
  pgp-keys/<name>/private.asc   armored private key, locked with its passphrase
```

There is no database or index. Every list in the UI is built by reading these directories.

### Storing and reading a passphrase-encrypted item

```mermaid
sequenceDiagram
  participant UI as React UI
  participant Go as Go backend
  participant Disk as Vault folder
  UI->>Go: EncryptAES({data, passphrase})
  Go-->>UI: armored OpenPGP message
  UI->>Go: SaveSymEn(folderPath, name, armored)
  Go->>Disk: write sym_lockr/<name>.key
  Note over UI,Disk: later
  UI->>Go: RetrieveSymEn()
  Go->>Disk: read sym_lockr/
  Go-->>UI: list of names
  UI->>Go: LoadEncryptedContent(name)
  Go->>Disk: read sym_lockr/<name>
  Go-->>UI: armored message
  UI->>Go: DecryptAES({encryptedData, passphrase})
  Go-->>UI: plaintext
```

1. The user enters text and a passphrase. `useGenKey` rejects non-ASCII input, then calls `EncryptAES`.
2. `EncryptAES` builds `crypto.PGP().Encryption().Password(...)`, encrypts, and returns the ASCII-armored message.
3. `useSaveKey` calls `KeyStore.SaveSymEn`, which writes the message to `sym_lockr/<name>.key`.
4. To read it back, `ShowDecryptedData` calls `LoadEncryptedContent(name)` and then `DecryptAES` with the passphrase the user types.

### Storing and reading a signed message for a recipient

1. In the key-generation modal (`KeyGenModal`, form `AsymmetricEncryptionForm`), the user supplies a recipient public key and a signing private key. They can take them from a stored key pair (`SelectPgpKeyPair`) or paste them in. They then enter the private-key passphrase and a message passphrase.
2. `HybEnc.EncryptAndSign` loads both keys with `crypto.NewKeyFromArmored` and `crypto.NewPrivateKeyFromArmored`, then encrypts with `.Password(...).Recipient(...).SigningKey(...)`.
3. `KeyStore.SaveHybEn` writes the armored result to `hyb_lockr/<name>.asc`.
4. The keyring page lists these files with `RetrieveAsymEn`, shows packet details with `RetrievePGPMsgInfo`, and loads the armor with `LoadAsymEnData`.
5. On the Cipher page (`routes/Cipher.tsx`), the user pastes or picks the message and keys. `HybDec.Decrypt` decrypts only. `DecryptAndValidate` also checks the signature against the sender's public key. `ValidateSignature` only reports whether the signature is valid.

### Key generation

`PgpKeysGen.GeneratePGPKeys` accepts `RSA` or `ECC`:

- **RSA** uses gopenpgp's `RFC4880` profile. The code accepts 3072 or 4096 bits; 4096 is requested through `constants.HighSecurity`.
- **ECC** uses the `RFC9580` profile, which makes version 6 keys.

The private key is locked with the user's passphrase (`LockKey`), and both keys are written with `pgp_fs.SavePgpPrivKey` / `SavePgpPublicKey`.

## Design decisions

- **Wails instead of Electron or a web server.** The Go code runs in the same process as the UI's webview, and the frontend reaches it only through bound methods, never over a network port. *Inferred:* Wails was chosen to get one native binary with a web UI and Go for the cryptography. The repository does not say why.
- **OpenPGP through `gopenpgp/v3`, not hand-built crypto.** No code calls AES or RSA directly. Every operation goes through gopenpgp handles, so the files are standard OpenPGP and other OpenPGP tools should be able to read them. *Inferred:* the reason is interoperability and avoiding home-made crypto. The repository does not say.
- **Algorithms come from gopenpgp profiles, not from MindLockr's own code.** These facts come from the pinned gopenpgp version (`v3.0.0-beta.2-proton`) and from parsing output of this code:
  - `EncryptAES` uses `crypto.PGP()`, the library's default profile. The output is a symmetric-key packet (v4) with AES-256 and a SEIPD v1 data packet (integrity check by MDC, not AEAD). The UI's "AES-256" label (hard-coded in `RetrieveSymEn`) matches this. The passphrase-to-key settings are the library's defaults.
  - RSA keys use the `RFC4880` profile (AES-256, SHA-256).
  - ECC keys use the `RFC9580` profile (v6 keys, Argon2 to protect the private key, AEAD).
  - The `Algorithm` field sent with `EncryptAES` is ignored by the backend.
- **The "hybrid" message has two ways in.** `EncryptAndSign` sets both `Password(...)` and `Recipient(...)`. The output holds one public-key packet for the recipient and one passphrase packet. A test run confirmed that the message decrypts with the recipient's private key or with the message passphrase alone. So the message is only as strong as the weaker of the two. *Inferred:* the passphrase is meant as a second way to open shared data. The code does not say.
- **Private keys are stored locked.** `private.asc` is written only after `LockKey`. `DecryptPgpPrivKey` unlocks it with the passphrase and returns the **unlocked** key in armored form to the frontend. `usePrivateKeyDecryption` clears it from UI state after 5 seconds. The `hyb_enc` and `hyb_dec` handles call `ClearPrivateParams` when they are done.
- **The file system is the database.** Each item is one file, and directory names give the type (`sym_lockr`, `hyb_lockr`, `pgp-keys`). This keeps the vault easy to inspect, back up or sync with ordinary tools. *Inferred:* simplicity was the goal.
- **The vault path is user-chosen and remembered by the UI.** It is stored in `localStorage` and set on the Go `Folder` singleton. The backend does not save it anywhere itself.

The code makes no other security claims, and this README makes none. In particular, the app has no master password, no auto-lock and no secure chat today. Earlier versions of this README described them as features.

## Running it

**Requirements**
- Go (as set in `go.mod`: `go 1.21`, toolchain `go1.23.0`).
- Node.js and npm.
- The Wails v2 CLI (`go.mod` pins `github.com/wailsapp/wails/v2 v2.9.2`). Install it with `go install github.com/wailsapp/wails/v2/cmd/wails@v2.9.2`. `wails doctor` reports any missing platform dependencies, such as WebKitGTK on Linux.

**Develop:** run this from the repository root. Wails runs `npm install` and `npm run dev` for the frontend, as set in `wails.json`, and opens the app with hot reload.

```bash
wails dev
```

**Build:** this writes a native binary to `build/bin/`.

```bash
wails build
```

**Test the Go code:** the tests are in `server/tests/`. They generate fresh keys each run and cover symmetric round trips, encrypt-and-sign, decrypt, and signature checks with the right and the wrong key.

```bash
go test ./server/...
```

**Build only the frontend:** this runs `tsc && vite build`.

```bash
cd frontend && npm ci && npm run build
```

`go test ./server/...` and the frontend build were run for this README and pass. `wails dev` and `wails build` were not run, because they need the Wails CLI and a native webview toolkit. There are no frontend tests.

## Scaling and next steps

These are proposals. None of them is built.

### More files

- **Bottleneck:** `RetrieveSymEn`, `RetrieveAsymEn` and `RetrievePgpKeys` read the whole directory on every call. `RetrievePgpKeys` also opens and parses every `public.asc` to find its algorithm. The cost grows with the number of items, and the UI calls these lists again after each save.
- **Step:** keep a small encrypted index (name, type, algorithm, fingerprint, timestamps) next to the vault and update it on write. Then list from the index and add paging in the UI.

### Larger files

- **Bottleneck:** every payload crosses the Wails bridge as one JSON string and is held whole in memory (`[]byte(req.Data)`, `decrypted.Bytes()`). Output is always ASCII-armored, which adds size. `useGenKey` also accepts ASCII text only, so binary files cannot be stored today.
- **Step:** pass file paths over the bridge, not file contents. Encrypt in Go with gopenpgp's streaming API (`EncryptingWriter` / `DecryptingReader`, both in the pinned version) and write binary rather than armored output for files. This is also the natural base for the empty `routes/files` pages.

### More users or devices

- **Bottleneck:** the app assumes one user and one vault. `Folder` is a global singleton. Files are written with `os.WriteFile`, which overwrites a file of the same name without warning and is not atomic. Nothing handles two devices writing to a synced folder at once.
- **Step:** write to a temporary file and rename it into place. Refuse or version name clashes. Detect sync conflicts. If several vaults are needed, carry the vault path in each call instead of in global state.

### Known limits in the current code

- Encrypted items and `private.asc` are written with mode `0644`, and directories with `0755` or `os.ModePerm`, so other local users can read them. The private key is still passphrase-locked. Writing these with `0600` / `0700` would be a simple change.
- Choosing `curve448` or either `-refresh` option in the key generator still produces Ed25519/X25519 keys. `GenECC` passes security levels 2–5 to `GenerateKeyWithSecurity`, but the `RFC9580` profile uses Ed448 only for `constants.HighSecurity` (1) and Ed25519 for every other value. A test run confirmed this.
- `LoadAsymEnData`, `RetrievePGPMsgInfo`, `DecryptPgpPrivKey` and the `pgp_fs` readers accept any path from the frontend. `LoadEncryptedContent` joins the given name onto the vault path without checking it. None of them confines reads to the vault.
- The Cipher page logs each decrypt response with `LogInfo(JSON.stringify(response))`, and that response includes the plaintext.
- `RetrieveKeyMoreInfo` always reports "Key Validity: Fully Valid". It is a fixed string, not a check.
- There is no delete: `server/filesystem/en/en_delete.go` is empty.
- The test file used to hold a fixed test key pair and its passphrase. The tests now generate keys each run, but the old key is still in the git history. Treat it as public.
- Testing is limited to one Go test package. There are no frontend or end-to-end tests.

## License

MIT. See [LICENSE](LICENSE).

## Contact

- **Author**: b0kic4
- **Email**: borisnikolic2302@gmail.com
