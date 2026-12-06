//! bit-anchor — delil mühürleme aracı.
//!
//! İzole, dar bir araç: dosyanın özetini hesaplar ve Ed25519 ile imzalar.
//! HTTP, DB, auth YOKTUR — Go platformu bu binary'yi `os/exec` ile çağırır.
//!
//! Kullanım:
//!   bit-anchor keygen                       → {"public_key": "...", "secret_key": "..."}
//!   bit-anchor seal <dosya> <secret_key_hex> → {"digest":"...","signature":"...","public_key":"..."}
//!   bit-anchor verify <dosya> <signature_hex> <public_key_hex>
//!   bit-anchor digest <dosya>               → {"blake3":"...","sha256":"..."}

use std::env;
use std::fs;
use std::process::ExitCode;

use ed25519_dalek::{Signature, Signer, SigningKey, Verifier, VerifyingKey};
use serde::Serialize;
use sha2::{Digest, Sha256};

#[derive(Serialize)]
struct SealOutput {
    digest: String,
    sha256: String,
    signature: String,
    public_key: String,
}

#[derive(Serialize)]
struct KeyOutput {
    public_key: String,
    secret_key: String,
}

#[derive(Serialize)]
struct DigestOutput {
    blake3: String,
    sha256: String,
}

fn main() -> ExitCode {
    let args: Vec<String> = env::args().skip(1).collect();
    match run(&args) {
        Ok(out) => {
            println!("{out}");
            ExitCode::SUCCESS
        }
        Err(err) => {
            eprintln!("hata: {err}");
            ExitCode::FAILURE
        }
    }
}

fn run(args: &[String]) -> Result<String, String> {
    match args.first().map(String::as_str) {
        Some("keygen") => {
            let mut csprng = rand_core::OsRng;
            let signing = SigningKey::generate(&mut csprng);
            let out = KeyOutput {
                public_key: hex::encode(signing.verifying_key().to_bytes()),
                secret_key: hex::encode(signing.to_bytes()),
            };
            to_json(&out)
        }
        Some("digest") => {
            let path = args.get(1).ok_or("dosya yolu gerekli")?;
            let data = read(path)?;
            let out = DigestOutput {
                blake3: blake3::hash(&data).to_hex().to_string(),
                sha256: hex::encode(Sha256::digest(&data)),
            };
            to_json(&out)
        }
        Some("seal") => {
            let path = args.get(1).ok_or("dosya yolu gerekli")?;
            let secret = args.get(2).ok_or("secret_key gerekli")?;
            let data = read(path)?;
            let signing = parse_signing_key(secret)?;
            let digest = blake3::hash(&data).to_hex().to_string();
            let signature = signing.sign(digest.as_bytes());
            let out = SealOutput {
                digest,
                sha256: hex::encode(Sha256::digest(&data)),
                signature: hex::encode(signature.to_bytes()),
                public_key: hex::encode(signing.verifying_key().to_bytes()),
            };
            to_json(&out)
        }
        Some("verify-digest") => {
            // Saf imza doğrulaması: içerik yerine digest metni verilir.
            let digest = args.get(1).ok_or("digest gerekli")?;
            let signature = args.get(2).ok_or("signature gerekli")?;
            let public = args.get(3).ok_or("public_key gerekli")?;
            let ok = verify_signature(digest, signature, public)?;
            Ok(format!("{{\"valid\":{ok}}}"))
        }
        Some("verify") => {
            let path = args.get(1).ok_or("dosya yolu gerekli")?;
            let signature = args.get(2).ok_or("signature gerekli")?;
            let public = args.get(3).ok_or("public_key gerekli")?;
            let data = read(path)?;
            let digest = blake3::hash(&data).to_hex().to_string();
            let ok = verify_signature(&digest, signature, public)?;
            Ok(format!("{{\"valid\":{ok}}}"))
        }
        Some(other) => Err(format!("bilinmeyen komut: {other}")),
        None => Err("komut gerekli: keygen|digest|seal|verify|verify-digest".into()),
    }
}

fn read(path: &str) -> Result<Vec<u8>, String> {
    fs::read(path).map_err(|e| format!("dosya okunamadı ({path}): {e}"))
}

fn parse_signing_key(hex_key: &str) -> Result<SigningKey, String> {
    let bytes = hex::decode(hex_key).map_err(|e| format!("secret_key hex: {e}"))?;
    let arr: [u8; 32] = bytes
        .try_into()
        .map_err(|_| "secret_key 32 bayt olmalı".to_string())?;
    Ok(SigningKey::from_bytes(&arr))
}

fn verify_signature(digest: &str, sig_hex: &str, pub_hex: &str) -> Result<bool, String> {
    let sig_bytes = hex::decode(sig_hex).map_err(|e| format!("signature hex: {e}"))?;
    let pub_bytes = hex::decode(pub_hex).map_err(|e| format!("public_key hex: {e}"))?;
    let sig_arr: [u8; 64] = sig_bytes
        .try_into()
        .map_err(|_| "imza 64 bayt olmalı".to_string())?;
    let pub_arr: [u8; 32] = pub_bytes
        .try_into()
        .map_err(|_| "public_key 32 bayt olmalı".to_string())?;

    let verifying = VerifyingKey::from_bytes(&pub_arr).map_err(|e| format!("public_key: {e}"))?;
    let signature = Signature::from_bytes(&sig_arr);
    Ok(verifying.verify(digest.as_bytes(), &signature).is_ok())
}

fn to_json<T: Serialize>(v: &T) -> Result<String, String> {
    serde_json::to_string(v).map_err(|e| format!("json: {e}"))
}

#[cfg(test)]
mod tests;
