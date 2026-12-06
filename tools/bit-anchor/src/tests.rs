//! bit-anchor birim testleri — saf kripto, dosya sistemi yok.

use super::*;
use ed25519_dalek::SigningKey;

fn test_key() -> SigningKey {
    // Deterministik test anahtarı (yalnız test)
    SigningKey::from_bytes(&[7u8; 32])
}

#[test]
fn seal_and_verify_roundtrip() {
    let signing = test_key();
    let data = b"mobbing evidence file content";
    let digest = blake3::hash(data).to_hex().to_string();

    let signature = signing.sign(digest.as_bytes());
    let sig_hex = hex::encode(signature.to_bytes());
    let pub_hex = hex::encode(signing.verifying_key().to_bytes());

    let ok = verify_signature(&digest, &sig_hex, &pub_hex).expect("verify");
    assert!(ok, "valid signature must be accepted");
}

#[test]
fn tampered_signature_rejected() {
    let signing = test_key();
    let digest = blake3::hash(b"evidence").to_hex().to_string();
    let signature = signing.sign(digest.as_bytes());

    let mut sig_bytes = signature.to_bytes();
    sig_bytes[0] ^= 0xFF; // corrupt
    let sig_hex = hex::encode(sig_bytes);
    let pub_hex = hex::encode(signing.verifying_key().to_bytes());

    let ok = verify_signature(&digest, &sig_hex, &pub_hex).expect("verify");
    assert!(!ok, "corrupted signature must be rejected");
}

#[test]
fn tampered_content_rejected() {
    let signing = test_key();
    let digest = blake3::hash(b"original evidence").to_hex().to_string();
    let signature = signing.sign(digest.as_bytes());

    let tampered = blake3::hash(b"altered evidence").to_hex().to_string();
    let sig_hex = hex::encode(signature.to_bytes());
    let pub_hex = hex::encode(signing.verifying_key().to_bytes());

    let ok = verify_signature(&tampered, &sig_hex, &pub_hex).expect("verify");
    assert!(!ok, "altered content must be rejected");
}

#[test]
fn digest_is_deterministic() {
    let a = blake3::hash(b"same content").to_hex().to_string();
    let b = blake3::hash(b"same content").to_hex().to_string();
    assert_eq!(a, b);

    let c = blake3::hash(b"other content").to_hex().to_string();
    assert_ne!(a, c);
}

#[test]
fn invalid_hex_key_errors() {
    assert!(parse_signing_key("zzzz").is_err());
    assert!(parse_signing_key("00").is_err()); // too short
}

#[test]
fn wrong_public_key_rejected() {
    let signing = test_key();
    let digest = blake3::hash(b"x").to_hex().to_string();
    let sig_hex = hex::encode(signing.sign(digest.as_bytes()).to_bytes());

    let other = SigningKey::from_bytes(&[9u8; 32]);
    let other_pub = hex::encode(other.verifying_key().to_bytes());

    let ok = verify_signature(&digest, &sig_hex, &other_pub).expect("verify");
    assert!(!ok, "different public key must be rejected");
}
