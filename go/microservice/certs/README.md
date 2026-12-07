# Certificados de confiança

O cliente MySQL pode usar as autoridades certificadoras do sistema com o parâmetro `tls=true` na DSN. O contêiner inclui essas autoridades. Se um ambiente exigir uma CA privada, provisione o certificado público na implantação e configure a cadeia de confiança em `lib/sqlx.go`. Chaves privadas e senhas pertencem ao ambiente de execução.
