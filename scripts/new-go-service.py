import argparse
import io
import os
from pathlib import Path
import subprocess
import tempfile
import zipfile


ROOT = Path(__file__).resolve().parents[1]
TEMPLATE = "HEAD:go/microservice"
SOURCE_MODULE = "example.com/microservice"


def create_service(module, destination):
    if destination.exists() or destination.is_symlink():
        raise ValueError(f"O destino já existe: {destination}")

    archive = subprocess.check_output(
        ["git", "archive", "--format=zip", TEMPLATE], cwd=ROOT
    )
    with tempfile.TemporaryDirectory(dir=destination.parent) as workspace:
        staging = Path(workspace) / "service"
        staging.mkdir()
        with zipfile.ZipFile(io.BytesIO(archive)) as files:
            files.extractall(staging)

        subprocess.run(
            ["go", "mod", "edit", "-module", module],
            check=True, cwd=staging, env={**os.environ, "GOWORK": "off"}
        )
        for source in staging.rglob("*.go"):
            code = source.read_text(encoding="utf-8")
            updated = code.replace(f'"{SOURCE_MODULE}/', f'"{module}/')
            if updated != code:
                source.write_text(updated, encoding="utf-8")

        if os.name == "nt":
            staging.rename(destination)
            return

        destination.mkdir()
        try:
            staging.replace(destination)
        except OSError:
            destination.rmdir()
            raise


def main():
    parser = argparse.ArgumentParser(description="Cria um serviço Go a partir do monorepo.")
    parser.add_argument("module", help="Caminho de módulo do novo serviço")
    parser.add_argument("destination", type=Path, help="Diretório novo em uma pasta existente")
    args = parser.parse_args()
    try:
        create_service(args.module, args.destination.absolute())
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        parser.exit(1, f"{error}\n")


if __name__ == "__main__":
    main()
