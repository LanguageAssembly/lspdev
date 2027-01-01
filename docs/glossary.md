---
description: "Definitions for the protocol, conformance and scenario terms the lspdev documentation uses."
---

# Glossary

Each term is defined as lspdev uses it. The first use of a term on any other page links here.

## Language Server Protocol

The JSON-RPC protocol an editor and a language server use to exchange hovers, diagnostics, edits and other language features. lspdev supports revisions 3.17 and 3.18.

<!-- zensical-glossary-aliases: LSP -->

## Language server

The program under test. It answers protocol requests about source code, and lspdev starts it or connects to it over stdio or TCP.

<!-- zensical-glossary-aliases: language servers -->

## metaModel

The official machine-readable description of every protocol message, published with the specification. lspdev vendors the 3.17 and 3.18 copies and validates messages against them.

## Base protocol

The framing layer under the protocol: a `Content-Length` header block followed by one JSON-RPC message of exactly that many bytes.

## Conformance rule

A check that enforces one part of the specification. It has a stable ID such as `LSP-SEM-004`, a severity taken from the specification's wording, and a link to the section it enforces.

<!-- zensical-glossary-aliases: conformance rules, rule ID -->

## Requirement catalog

The normative statements extracted from the 3.17 and 3.18 specification text. Coverage reports which of them a rule checks today.

## Violation

One message that breaks a conformance rule, reported with the frame number, the side that sent it, the method and a JSON pointer to the faulty value.

<!-- zensical-glossary-aliases: violations -->

## Probe battery

The requests `lspdev check` plans from the capabilities a server advertises, so a server is exercised without anyone writing a test.

## Capability

A feature a client or server declares during `initialize`, such as `hoverProvider`. It decides which requests are valid in the session.

<!-- zensical-glossary-aliases: capabilities -->

## Client profile

The set of client capabilities lspdev presents to the server. The built-in profiles are `minimal`, `maximal`, `vscode`, `neovim`, `zed`, `lsp4ij` and `helix`.

<!-- zensical-glossary-aliases: client profiles -->

## Exit class

The number a command exits with, which names the kind of outcome: 20 for a protocol violation, 30 for a failed assertion, 60 for a result that could not be decided. Scripts branch on it instead of parsing text.

<!-- zensical-glossary-aliases: exit classes -->

## Indeterminate result

An outcome lspdev could not decide, for example because a run stopped early. It exits 60. It says nothing about whether the server is correct.

<!-- zensical-glossary-aliases: indeterminate results, indeterminate -->

## JSON envelope

The single line of JSON a command prints with `--format json`. Its keys come in a fixed order, so the same input gives the same bytes.

## Scenario suite

A YAML or JSON file of cases, each a list of steps to run against the server and the answers to expect.

<!-- zensical-glossary-aliases: scenario suites -->

## Marker

An inline annotation in a fixture document that names a position or a range. lspdev removes it before sending the text, so a test can point at code without counting columns.

<!-- zensical-glossary-aliases: markers -->

## Golden file

A committed copy of the expected text, compared with what a server's edits produce.

<!-- zensical-glossary-aliases: golden files, golden copies -->

## Interface snapshot

A deterministic file recording what a server advertises. `lspdev diff` compares two of them, or one with a live server, and exits 40 when the interface changed.

<!-- zensical-glossary-aliases: interface snapshots -->

## Position encoding

The unit a position's `character` counts: UTF-16 code units by default, or UTF-8 or UTF-32 when client and server negotiate it.

## WorkspaceEdit

A set of text edits and file operations a server asks the client to apply. lspdev applies it to an in-memory copy of the workspace, by the client's rules.

## Autofix

A code action whose edit changes the source to resolve a diagnostic.

<!-- zensical-glossary-aliases: autofixes -->

## Push diagnostics

Diagnostics a server sends on its own with `textDocument/publishDiagnostics`.

## Pull diagnostics

Diagnostics the client asks for with `textDocument/diagnostic` or `workspace/diagnostic`.

## Recording

A JSONL file holding every message of a session, captured by `lspdev proxy`. It can be replayed against a new build or turned into a scenario suite.

<!-- zensical-glossary-aliases: recordings -->

## Lab server

The fixture language server in this repository. It has 49 named faults, which prove that lspdev detects what it claims to detect.

## Fault

One deliberate defect the lab server can be started with, such as `semantic.overlapping-quickfix`.

<!-- zensical-glossary-aliases: faults -->

## SARIF

The Static Analysis Results Interchange Format. `lspdev check --format sarif` writes it, and GitHub code scanning can display it.
