{
  lib,
  buildGoModule,
  buildNpmPackage,
  esbuild,
  bash,
}:

let
  # gomarkdoc for generating API docs from Go comments
  gomarkdoc = buildGoModule {
    pname = "gomarkdoc";
    version = "1.1.0";
    src = builtins.fetchGit {
      url = "https://github.com/princjef/gomarkdoc";
      rev = "e62c5abf78916697dbc4b25f590deb28f26f5184";
      ref = "refs/tags/v1.1.0";
    };
    vendorHash = "sha256-gCuYqk9agH86wfGd7k6QwLUiG3Mv6TrEd9tdyj8AYPs=";
    doCheck = false;
  };

  web = buildNpmPackage {
    pname = "nara-web";
    version = "latest";
    src = lib.cleanSource ../.;
    #npmDepsHash = lib.fakeHash; # DO NOT REMOVE THIS COMMENT
    npmDepsHash = "sha256-G8A/csiE482MOjnuRp/J3np/P9YgEMctQK/5BK41nOk=";
    nativeBuildInputs = [ esbuild gomarkdoc bash ];

    makeCacheWritable = true; # necessary for git pull on mermaid dependency

    dontNpmBuild = true;

    buildPhase = ''
      runHook preBuild
      npm run build
      # Generate API docs from Go source
      ${bash}/bin/bash ./scripts/gen-api-docs.sh
      # Astro hashes absolute file paths into its output: scoped CSS class
      # names for components outside the Astro root (Starlight, in the
      # hoisted ./node_modules) and the uid of every hydrated island. Those
      # paths contain the random sandbox build dir, so strip it to keep the
      # output reproducible. --replace-fail flags an Astro upgrade that
      # moves this code.
      buildDir=$(pwd -P)
      substituteInPlace node_modules/astro/dist/core/compile/compile.js \
        --replace-fail 'return normalizedFilename;' \
                       "return normalizedFilename.replace('$buildDir/', '/');"
      substituteInPlace node_modules/astro/dist/runtime/server/render/component.js \
        --replace-fail "\''${metadata.componentUrl}" \
                       "\''${String(metadata.componentUrl).replace('$buildDir/', '/')}"
      ./node_modules/.bin/astro build --root docs --config astro.config.mjs
      mkdir -p nara-web/public/docs
      cp -r docs/dist/. nara-web/public/docs
      runHook postBuild
    '';

    installPhase = ''
      runHook preInstall
      mkdir -p $out/docs
      cp nara-web/public/app.js $out/app.js
      cp nara-web/public/app.css $out/app.css
      cp nara-web/public/vendor.css $out/vendor.css
      cp -r nara-web/public/docs/. $out/docs/
      runHook postInstall
    '';
  };
in
buildGoModule {
  pname = "nara";
  version = "latest";
  src = lib.cleanSource ../.;
  vendorHash = "sha256-ePnt6SUPosm8k5bwEHoqIhOlPciIVPTrc9MWXaLpiGs=";
  subPackages = [ "cmd/nara" ];
  # Without DWARF the darwin linker sees no temp-dir paths, so the Mach-O
  # LC_UUID it derives is the same on every build.
  ldflags = [ "-w" ];

  preBuild = ''
    echo "Copying prebuilt web assets..."
    cp ${web}/app.js nara-web/public/app.js
    cp ${web}/app.css nara-web/public/app.css
    cp ${web}/vendor.css nara-web/public/vendor.css
    mkdir -p nara-web/public/docs
    cp -r ${web}/docs/. nara-web/public/docs
  '';

  meta = with lib; {
    description = "friendly network";
    homepage = "https://github.com/eljojo/nara";
    license = licenses.mit;
    platforms = platforms.linux ++ platforms.darwin;
  };
}
