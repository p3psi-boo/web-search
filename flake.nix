{
  description = "Go development environment (flake)";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs = { self, nixpkgs, flake-utils }:
    flake-utils.lib.eachDefaultSystem (system:
      let
        pkgs = import nixpkgs { inherit system; };

        # Choose your Go version here:
        # - pkgs.go: default Go in nixpkgs
        # - pkgs.go_1_22 / pkgs.go_1_23 ... (depending on nixpkgs)
        go = pkgs.go;
      in
      {
        devShells.default = pkgs.mkShell {
          packages = with pkgs; [
            go
            just

            # Toolchain (needed when CGO is enabled)
            gcc

            # Convenience (used for detached smoke tests)
            tmux

            # LSP / IDE
            gopls

            # Common Go tools (goimports, etc.)
            gotools

            # Debugger
            delve

            # Lint
            golangci-lint
          ];

          shellHook = ''
            export GOPATH="$PWD/.gopath"
            export GOMODCACHE="$GOPATH/pkg/mod"
            export GOCACHE="$PWD/.gocache"

            echo "Go dev shell ready."
            echo "go version: $(go version)"
          '';
        };
      });
}
