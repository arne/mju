{
  description = "mju — a TUI music player for Subsonic servers";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" ];
      forAll = f: nixpkgs.lib.genAttrs systems (s: f nixpkgs.legacyPackages.${s});
      version = "0.1.1";
    in
    {
      packages = forAll (pkgs: rec {
        mju = pkgs.buildGoModule {
          pname = "mju";
          inherit version;
          src = self;
          vendorHash = "sha256-Lv+FHvSmJ/l7PHOrRnyIsWTqrNr9WR6meuqyFJrucdU=";
          ldflags = [ "-s" "-w" "-X main.version=${version}" ];
          nativeBuildInputs = [ pkgs.makeWrapper ];
          postInstall = ''
            wrapProgram $out/bin/mju --prefix PATH : ${pkgs.lib.makeBinPath [ pkgs.mpv ]}
            install -Dm644 ${./packaging/fjordxy-app.json} $out/share/fjordxy/apps/mju.json
            install -Dm644 ${./packaging/mju.desktop} $out/share/applications/mju.desktop
          '';
          meta = {
            description = "A TUI music player for Subsonic servers";
            homepage = "https://github.com/arne/mju";
            mainProgram = "mju";
            platforms = pkgs.lib.platforms.linux;
          };
        };
        default = mju;
      });

      devShells = forAll (pkgs: {
        default = pkgs.mkShell {
          packages = [ pkgs.go pkgs.gopls pkgs.mpv pkgs.playerctl ];
        };
      });
    };
}
